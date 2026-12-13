package main

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParseFlags(t *testing.T) {
	c, err := parseFlags([]string{"-listen", ":1", "-allow-subject", "a", "-allow-subject", "b"})
	require.NoError(t, err)
	require.Equal(t, []string{"a", "b"}, c.http.Subjects)
	require.Equal(t, "drive", c.access)

	_, err = parseFlags([]string{"-issuer", "https://id.example.com"})
	require.ErrorContains(t, err, "need -listen")
	_, err = parseFlags([]string{"stray"})
	require.ErrorContains(t, err, "stray")
}

func TestParseAccess(t *testing.T) {
	for _, level := range []string{"read-only", "drive", "admin"} {
		_, err := parseAccess(level)
		require.NoError(t, err)
	}
	_, err := parseAccess("")
	require.Error(t, err)
}
