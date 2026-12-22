package ingest

import (
	"testing"

	"github.com/kidyoh/tailbee/internal/model"
)

func TestCrashOutputIsAnError(t *testing.T) {
	for line, want := range map[string]model.Level{
		"TypeError: cart is undefined":                              model.LevelError,
		"Error: connect ECONNREFUSED 127.0.0.1:5432":                model.LevelError,
		"Error [ERR_MODULE_NOT_FOUND]: Cannot find package 'x'":     model.LevelError,
		"Uncaught ReferenceError: foo is not defined":               model.LevelError,
		"Traceback (most recent call last):":                        model.LevelError,
		"ModuleNotFoundError: No module named 'flask'":              model.LevelError,
		"sqlalchemy.exc.OperationalError: could not connect":        model.LevelError,
		"java.lang.IllegalStateException: closed":                   model.LevelError,
		"Caused by: java.net.ConnectException: refused":             model.LevelError,
		"app.rb:3:in 'Integer#/': divided by 0 (ZeroDivisionError)": model.LevelError,
		"thread 'main' panicked at src/main.rs:2:5:":                model.LevelFatal,
		"0 errors, 2 files compiled":                                model.LevelUnknown,
		"ErrorBoundary mounted":                                     model.LevelUnknown,
		"Compiled without a TypeError: great":                       model.LevelUnknown,
		"registered handler for ValidationError":                    model.LevelUnknown,
		"INFO retrying after TimeoutError: attempt 2":               model.LevelInfo,
	} {
		if got := DetectLevel(line); got != want {
			t.Errorf("%q: %v, want %v", line, got, want)
		}
	}
}
