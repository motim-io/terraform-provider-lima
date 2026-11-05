package lima_test

import "errors"

// Test sentinel errors shared across error-checking tests.
var (
	errTestFail         = errors.New("test fail")
	errTestExit         = errors.New("exit status 1")
	errTestSomething    = errors.New("something else")
	errTestNetExit      = errors.New("exit status 1")
	errTestNetSomething = errors.New("something else")

	errMockTemplateResolution = errors.New("mock template resolution failed")
	errMockMarshal            = errors.New("mock marshal failed")
	errMockUnmarshal          = errors.New("mock unmarshal failed")
	errMockMarshalOpts        = errors.New("mock marshal options failed")
	errMockValidate           = errors.New("mock validate failed")
	errExit                   = errors.New("exit")
	errExitStatus             = errors.New("exit status 1")
	errOriginal               = errors.New("original error")
)
