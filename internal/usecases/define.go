package usecases

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/jsonschema-go/jsonschema"

	"example.com/dynamis-code/apps-template/internal/identity"
)

// Define registers a typed use case. Input and output JSON schemas are derived
// from TIn and TOut at composition time, so every surface consumes the same
// contract without hand-maintained schema copies. An output type may supply
// OutputJSONSchema when its JSON encoding includes extensible fields.
func Define[TIn, TOut any](meta Meta, handler Handler[TIn, TOut], options ...Option) (*Descriptor, error) {
	if handler == nil {
		return nil, fmt.Errorf("use case %q: handler is required", meta.ID)
	}
	inputSchema, err := schemaFor[TIn]()
	if err != nil {
		return nil, fmt.Errorf("use case %q input schema: %w", meta.ID, err)
	}
	var outputSchema json.RawMessage
	var output TOut
	if custom, ok := any(output).(interface {
		OutputJSONSchema() (json.RawMessage, error)
	}); ok {
		outputSchema, err = custom.OutputJSONSchema()
	} else {
		outputSchema, err = schemaFor[TOut]()
	}
	if err != nil {
		return nil, fmt.Errorf("use case %q output schema: %w", meta.ID, err)
	}
	decode := func(raw json.RawMessage) (any, error) {
		var input TIn
		if err := json.Unmarshal(raw, &input); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidInput, err)
		}
		return input, nil
	}
	invoke := func(ctx context.Context, ex Execution, input any) (Response, error) {
		typed, ok := input.(TIn)
		if !ok {
			return Response{}, fmt.Errorf("%w: handler input type mismatch", ErrInvalidInput)
		}
		reply, err := handler(ctx, ex, typed)
		if err != nil {
			return Response{}, err
		}
		return Response{Data: reply.Data, Summary: reply.Summary, Reference: reply.Reference}, nil
	}
	meta.Permissions = append([]identity.Permission(nil), meta.Permissions...)
	descriptor := &Descriptor{
		Meta: meta, inputSchema: inputSchema, outputSchema: outputSchema,
		decodeInput: decode, invoke: invoke,
	}
	for _, option := range options {
		if option != nil {
			option(descriptor)
		}
	}
	return descriptor, nil
}

// BatchInput is the standard envelope for first-class batch use cases.
type BatchInput[T any] struct {
	Items []T `json:"items"`
}

type BatchHandler[TIn, TOut any] func(ctx context.Context, ex Execution, input BatchInput[TIn]) (BatchReply[TOut], error)

// DefineBatch registers a first-class batch use case. Batch semantics are
// declared explicitly in Meta.Batch; the kernel enforces item limits and
// duplicate handling before handing normalized items to the handler.
func DefineBatch[TIn, TOut any](meta Meta, handler BatchHandler[TIn, TOut], options ...Option) (*Descriptor, error) {
	if meta.Batch == nil {
		return nil, fmt.Errorf("use case %q: batch metadata is required", meta.ID)
	}
	if handler == nil {
		return nil, fmt.Errorf("use case %q: batch handler is required", meta.ID)
	}
	descriptor, err := Define(meta, func(ctx context.Context, ex Execution, input BatchInput[TIn]) (Reply[BatchReply[TOut]], error) {
		reply, err := handler(ctx, ex, input)
		if err != nil {
			return Reply[BatchReply[TOut]]{}, err
		}
		summary := fmt.Sprintf("%s processed %d item(s).", meta.Title, len(reply.Items))
		return Reply[BatchReply[TOut]]{Data: reply, Summary: summary}, nil
	}, options...)
	if err != nil {
		return nil, err
	}
	return descriptor, nil
}

// RawHandler is a JSON-in/JSON-out handler for compatibility adapters while a
// capability migrates to a typed Define call.
type RawHandler func(ctx context.Context, ex Execution, raw json.RawMessage) (Response, error)

// DefineRaw registers a use case from explicit schemas. Prefer Define/DefineBatch
// for new code.
func DefineRaw(meta Meta, inputSchema, outputSchema json.RawMessage, handler RawHandler, options ...Option) (*Descriptor, error) {
	if handler == nil || len(inputSchema) == 0 {
		return nil, fmt.Errorf("use case %q: handler and input schema are required", meta.ID)
	}
	if len(outputSchema) == 0 {
		outputSchema = json.RawMessage(`{"type":"object"}`)
	}
	decode := func(raw json.RawMessage) (any, error) {
		return append(json.RawMessage(nil), raw...), nil
	}
	invoke := func(ctx context.Context, ex Execution, input any) (Response, error) {
		raw, ok := input.(json.RawMessage)
		if !ok {
			return Response{}, fmt.Errorf("%w: raw handler input type mismatch", ErrInvalidInput)
		}
		return handler(ctx, ex, raw)
	}
	meta.Permissions = append([]identity.Permission(nil), meta.Permissions...)
	descriptor := &Descriptor{Meta: meta, inputSchema: append(json.RawMessage(nil), inputSchema...), outputSchema: append(json.RawMessage(nil), outputSchema...), decodeInput: decode, invoke: invoke}
	for _, option := range options {
		if option != nil {
			option(descriptor)
		}
	}
	return descriptor, nil
}

func schemaFor[T any]() (json.RawMessage, error) {
	schema, err := jsonschema.For[T](nil)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(schema)
	if err != nil {
		return nil, err
	}
	return raw, nil
}
