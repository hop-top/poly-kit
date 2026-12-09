package svc_test

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"

	kitcli "hop.top/kit/go/console/cli"
	"hop.top/kit/go/console/cli/conformance/svc"
)

func runToken(t *testing.T, args ...string) string {
	t.Helper()
	viper.Reset()
	t.Cleanup(viper.Reset)
	root := kitcli.New(kitcli.Config{Name: "tool", Version: "0.0.0", DisableValidate: true})
	root.Cmd.AddCommand(svc.Cmd())
	var buf bytes.Buffer
	root.Cmd.SetOut(&buf)
	root.Cmd.SetErr(&bytes.Buffer{})
	root.Cmd.SetArgs(append([]string{"svc", "token"}, args...))
	require.NoError(t, root.Cmd.Execute())
	return buf.String()
}

func TestTokenMintRevoke_FormatJSON(t *testing.T) {
	db := filepath.Join(t.TempDir(), "claims.db")

	var minted map[string]any
	out := runToken(t, "mint", "--claims-db", db, "--tenant", "acme",
		"--scope", "grade:acme", "--format", "json")
	require.NoError(t, json.Unmarshal([]byte(out), &minted), "stdout: %q", out)
	require.Equal(t, "minted", minted["action"])
	require.Equal(t, "acme", minted["tenant"])
	require.Equal(t, "active", minted["status"])
	tok, _ := minted["token"].(string)
	require.NotEmpty(t, tok)
	id, _ := minted["token_id"].(string)
	require.NotEmpty(t, id)

	// The token is exposed once, on mint; the listing never carries it.
	list := runToken(t, "list", "--claims-db", db, "--format", "json")
	require.False(t, strings.Contains(list, tok), "list leaked the token")

	var revoked map[string]any
	out = runToken(t, "revoke", id, "--claims-db", db, "--format", "json")
	require.NoError(t, json.Unmarshal([]byte(out), &revoked), "stdout: %q", out)
	require.Equal(t, id, revoked["token_id"])
	require.Equal(t, "revoked", revoked["action"])
}
