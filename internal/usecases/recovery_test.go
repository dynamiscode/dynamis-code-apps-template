package usecases_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"example.com/dynamis-code/apps-template/internal/identity"
	"example.com/dynamis-code/apps-template/internal/usecases"
)

type recoveryAuthorizer struct {
	allowed       map[identity.Permission]bool
	recovery      map[identity.Permission]bool
	recoveryCalls []identity.Permission
	normalErr     error
	recoveryErr   error
}

func (a *recoveryAuthorizer) PlanResourceAccess(_ context.Context, actor identity.Principal, _ identity.WorkspaceID, permission identity.Permission) (identity.ResourceAccessPlan, error) {
	if a.normalErr != nil {
		return identity.ResourceAccessPlan{}, a.normalErr
	}
	if !a.allowed[permission] {
		return identity.ResourceAccessPlan{}, identity.ErrForbidden
	}
	return identity.ResourceAccessPlan{UserID: actor.UserID, Grants: [][]identity.RoleCondition{nil}}, nil
}

func (a *recoveryAuthorizer) PlanOwnerRecoveryAccess(_ context.Context, actor identity.Principal, _ identity.WorkspaceID, permission identity.Permission) (identity.ResourceAccessPlan, error) {
	a.recoveryCalls = append(a.recoveryCalls, permission)
	if a.recoveryErr != nil {
		return identity.ResourceAccessPlan{}, a.recoveryErr
	}
	if !a.recovery[permission] {
		return identity.ResourceAccessPlan{}, identity.ErrForbidden
	}
	return identity.ResourceAccessPlan{UserID: actor.UserID, Grants: [][]identity.RoleCondition{nil}}, nil
}

func TestKernelOwnerRecoveryFallbackOnlyWhenNormalAccessFails(t *testing.T) {
	registry := usecases.NewRegistry()
	calls := 0
	sawPlan := false
	descriptor, err := usecases.Define[struct{}, string](usecases.Meta{
		ID: "clients_delete", Version: "v1", Title: "Delete client", Description: "Permanently delete a client.",
		Permissions: []identity.Permission{"clients:delete"}, PrincipalKinds: usecases.UserPrincipalKinds(),
		Risk: usecases.RiskWrite, Classification: usecases.OrdinaryAction(),
		Scope: usecases.ScopeWorkspace,
	}, func(_ context.Context, ex usecases.Execution, _ struct{}) (usecases.Reply[string], error) {
		calls++
		plan, ok := ex.Plans["clients:delete"]
		sawPlan = ok && plan.UserID == 7 && len(plan.Grants) == 1
		return usecases.Reply[string]{Data: "deleted"}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := registry.Register(descriptor); err != nil {
		t.Fatal(err)
	}
	actor := actorFixture()
	request := usecases.Request{
		UseCase: descriptor.ID, Surface: usecases.SurfaceAPI, PrincipalKind: actor.kind,
		Actor: actor.principal, WorkspaceID: actor.workspace, Input: json.RawMessage(`{}`),
	}

	// Normal access succeeds: recovery is not consulted.
	normal := &recoveryAuthorizer{
		allowed:  map[identity.Permission]bool{"clients:delete": true},
		recovery: map[identity.Permission]bool{"clients:delete": true},
	}
	kernel, err := usecases.NewKernel(registry, normal)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := kernel.Execute(context.Background(), request); err != nil {
		t.Fatalf("normal execute: %v", err)
	}
	if len(normal.recoveryCalls) != 0 || calls != 1 || !sawPlan {
		t.Fatalf("normal access consulted recovery: calls=%d recovery=%v sawPlan=%v", calls, normal.recoveryCalls, sawPlan)
	}

	// Feature-restricted owner uses the recovery plan.
	recovery := &recoveryAuthorizer{
		allowed:  map[identity.Permission]bool{},
		recovery: map[identity.Permission]bool{"clients:delete": true},
	}
	kernel, err = usecases.NewKernel(registry, recovery)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := kernel.Execute(context.Background(), request); err != nil {
		t.Fatalf("recovery execute: %v", err)
	}
	if len(recovery.recoveryCalls) != 1 || recovery.recoveryCalls[0] != "clients:delete" || calls != 2 || !sawPlan {
		t.Fatalf("recovery did not authorize: calls=%d recovery=%v sawPlan=%v", calls, recovery.recoveryCalls, sawPlan)
	}

	// Denied recovery stays forbidden and never runs the handler.
	denied := &recoveryAuthorizer{allowed: map[identity.Permission]bool{}, recovery: map[identity.Permission]bool{}}
	kernel, err = usecases.NewKernel(registry, denied)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := kernel.Execute(context.Background(), request); !errors.Is(err, usecases.ErrForbidden) {
		t.Fatalf("denied recovery error = %v, want forbidden", err)
	}
	if calls != 2 || len(denied.recoveryCalls) != 1 {
		t.Fatalf("denied recovery ran handler: calls=%d recovery=%v", calls, denied.recoveryCalls)
	}

	databaseErr := errors.New("database unavailable")
	for _, test := range []struct {
		name         string
		auth         *recoveryAuthorizer
		wantRecovery int
	}{
		{name: "normal", auth: &recoveryAuthorizer{normalErr: databaseErr}},
		{name: "recovery", auth: &recoveryAuthorizer{recoveryErr: databaseErr}, wantRecovery: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			kernel, err := usecases.NewKernel(registry, test.auth)
			if err != nil {
				t.Fatal(err)
			}
			_, err = kernel.Execute(context.Background(), request)
			if !errors.Is(err, databaseErr) || errors.Is(err, usecases.ErrForbidden) || len(test.auth.recoveryCalls) != test.wantRecovery {
				t.Fatalf("error=%v recovery calls=%v", err, test.auth.recoveryCalls)
			}
		})
	}

	// Authorizers without the optional extension cannot broaden access.
	var authorizer usecases.Authorizer = &fakeAuthorizer{}
	kernel, err = usecases.NewKernel(registry, authorizer)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := kernel.Execute(context.Background(), request); !errors.Is(err, usecases.ErrForbidden) {
		t.Fatalf("plain authorizer error = %v, want forbidden", err)
	}
}
