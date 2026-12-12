package service

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateEmailVerified(t *testing.T) {
	for _, tc := range []struct {
		name         string
		id, ui       map[string]any
		allowMissing bool
		wantErr      bool
	}{
		{name: "id token true", id: map[string]any{"email_verified": true}, wantErr: false},
		{name: "userinfo true", ui: map[string]any{"email_verified": true}, wantErr: false},
		{name: "id false always rejected even allow", id: map[string]any{"email_verified": false}, allowMissing: true, wantErr: true},
		{name: "userinfo false always rejected even allow", ui: map[string]any{"email_verified": false}, allowMissing: true, wantErr: true},
		{name: "id true but userinfo false rejected", id: map[string]any{"email_verified": true}, ui: map[string]any{"email_verified": false}, wantErr: true},
		{name: "missing rejected by default", wantErr: true},
		{name: "missing allowed by compatibility switch", allowMissing: true, wantErr: false},
		{name: "string true accepted", ui: map[string]any{"email_verified": "true"}, wantErr: false},
		{name: "unknown value rejected", ui: map[string]any{"email_verified": "yes"}, allowMissing: true, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateEmailVerified(tc.id, tc.ui, tc.allowMissing)
			if tc.wantErr {
				require.Error(t, err)
				var se *ServiceError
				require.True(t, errors.As(err, &se))
				assert.Equal(t, CodeAuthInvalid, se.Code)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}
