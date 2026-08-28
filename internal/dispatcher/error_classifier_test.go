package dispatcher

import (
	"errors"
	"net/textproto"
	"testing"
)

func TestClassifySMTPError(t *testing.T) {
	// Permanent 5xx errors
	permProto := &textproto.Error{Code: 550, Msg: "User unknown"}
	if ClassifySMTPError(permProto) != ErrorPermanent {
		t.Errorf("expected 550 error to be permanent")
	}

	permString := errors.New("554 5.7.1 recipient address rejected: access denied")
	if ClassifySMTPError(permString) != ErrorPermanent {
		t.Errorf("expected 554 string error to be permanent")
	}

	// Transient 4xx errors
	transProto := &textproto.Error{Code: 421, Msg: "Service not available, closing transmission channel"}
	if ClassifySMTPError(transProto) != ErrorTransient {
		t.Errorf("expected 421 error to be transient")
	}

	transString := errors.New("dial tcp 127.0.0.1:1025: connectex: No connection could be made because the target machine actively refused it.")
	if ClassifySMTPError(transString) != ErrorTransient {
		t.Errorf("expected connection refused to be transient")
	}

	timeoutString := errors.New("i/o timeout")
	if ClassifySMTPError(timeoutString) != ErrorTransient {
		t.Errorf("expected timeout to be transient")
	}
}
