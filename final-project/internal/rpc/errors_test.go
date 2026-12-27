package rpc

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestDomainErrorsSurviveTheNetwork(t *testing.T) {
	for _, known := range domainErrors {
		sent := toStatus(fmt.Errorf("wrapped: %w", known.err))

		assert.Equal(t, known.code, status.Code(sent), known.reason)
		assert.ErrorIs(t, fromStatus(sent), known.err, known.reason)
	}
}

func TestInternalErrorsAreHidden(t *testing.T) {
	sent := toStatus(errors.New("password of the database is wrong"))

	assert.Equal(t, codes.Internal, status.Code(sent))
	assert.NotContains(t, sent.Error(), "password")
}

func TestUnavailable(t *testing.T) {
	received := fromStatus(status.Error(codes.Unavailable, "connection refused"))

	assert.ErrorIs(t, received, ErrUnavailable)
	assert.Equal(t, codes.Unavailable, status.Code(toStatus(received)))
}
