package root

import "example.com/dynamis-code/apps-template/internal/usecases"

// composedUseCaseCaptureKey lets tests observe the real composed registry and
// exposure through the startup context without a second registration path.
type composedUseCaseCaptureKey struct{}

type composedUseCaseCapture struct {
	Registry *usecases.Registry
	Exposure usecases.Exposure
}
