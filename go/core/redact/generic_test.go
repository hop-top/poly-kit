package redact_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"hop.top/kit/go/core/redact"
)

// generic-api-key in the default policy, through Apply: what it must
// redact, what it must leave alone, and the limits it has. Values are
// synthetic and match no provider's key format.

func genericRedactor(t *testing.T) *redact.Redactor {
	t.Helper()
	r, err := redact.NewEmbedded()
	require.NoError(t, err)
	_, err = r.SetReplacement(redact.Tag)
	require.NoError(t, err)
	return r
}

type genericHit struct{ in, secret string }

func assertGenericRedacted(t *testing.T, r *redact.Redactor, cases []genericHit) {
	t.Helper()
	for _, c := range cases {
		want := strings.Replace(c.in, c.secret, "<generic-api-key>", 1)
		assert.Equal(t, want, r.Apply(c.in), "%q", c.in)
	}
}

func assertGenericKept(t *testing.T, r *redact.Redactor, cases []string) {
	t.Helper()
	for _, in := range cases {
		assert.Equal(t, in, r.Apply(in), "%q", in)
	}
}

// Random values and passphrases under secret-like names, including
// names that usually hold a reference (secretName, existingSecret,
// *_env, *_path, *_file) when the value is plainly a secret.
func TestGeneric_SecretValuesRedacted(t *testing.T) {
	assertGenericRedacted(t, genericRedactor(t), []genericHit{
		{"DB_PASSWORD=velvet-otter-quarry-ladder-88\n", "velvet-otter-quarry-ladder-88"},
		{"secret = \"tangerine-saddle-9-pewter\"\n", "tangerine-saddle-9-pewter"},
		{"  password: Zx81kQ0vT2mN7pLw\n", "Zx81kQ0vT2mN7pLw"},
		{"client_secret = \"q7Rm3Kz9Wv2Lp8Xc4Nb6Td1Fy5Hs0Ju\"\n", "q7Rm3Kz9Wv2Lp8Xc4Nb6Td1Fy5Hs0Ju"},
		{"{\"api_key\": \"Wq4Ez8Rt2Yu6Io0Pa3Sd7Fg1Hj5Kl9Zx\"}", "Wq4Ez8Rt2Yu6Io0Pa3Sd7Fg1Hj5Kl9Zx"},
		{"token: Mf3Qx9Lk2Vb7\n", "Mf3Qx9Lk2Vb7"},
		{"export AUTH_TOKEN=Rk2Pq8Vz5Tn1Wm7Ls4Xb9Cd3Hf6Jg0Ya2Ue8Io5\n", "Rk2Pq8Vz5Tn1Wm7Ls4Xb9Cd3Hf6Jg0Ya2Ue8Io5"},
		{"api_key = 'f4c9a1e7b3d20865c7e1a9f3b5d70246'\n", "f4c9a1e7b3d20865c7e1a9f3b5d70246"},
		{"[default]\nsecret_key = Tz6Wn1Qr8Lm3Vk5Pb0Xs7Hd2Gf4Jc9Ya\n", "Tz6Wn1Qr8Lm3Vk5Pb0Xs7Hd2Gf4Jc9Ya"},
		{"  secretName: Hq7Lz2Vx9Kp4Wm1Rt6Bn3Cs8Dj5Fy0Gu2Ea7Io4\n", "Hq7Lz2Vx9Kp4Wm1Rt6Bn3Cs8Dj5Fy0Gu2Ea7Io4"},
		{"  existingSecret: Pz3Kx8Wq1Lm6Vt9Rb4Nc7Hs2Jd5Fg0Ya\n", "Pz3Kx8Wq1Lm6Vt9Rb4Nc7Hs2Jd5Fg0Ya"},
		{"secret_ref = \"Xn5Bq2Wz8Lk4Tv1Rm7Pc3Hj6Ds9Fy0Ga\"\n", "Xn5Bq2Wz8Lk4Tv1Rm7Pc3Hj6Ds9Fy0Ga"},
		{"  password_env: Vb8Nq3Lz6Wk1Xr9Tm4Pc7\n", "Vb8Nq3Lz6Wk1Xr9Tm4Pc7"},
		{"  api_key_path: Kd4Rz9Wq2Lx7Vm1Tn6Bp3Hs8\n", "Kd4Rz9Wq2Lx7Vm1Tn6Bp3Hs8"},
		{"  existingSecretPasswordKey: Gy5Tq0Wm3Lz8Kv2Rx7Np4\n", "Gy5Tq0Wm3Lz8Kv2Rx7Np4"},
		{"  credentials_file: Wm2Qz7Lk4Vx9Tr1Bn6\n", "Wm2Qz7Lk4Vx9Tr1Bn6"},
		{"  password: \"ember-quarry-mosaic-17\"\n", "ember-quarry-mosaic-17"},
		{"access_token = \"Nq3Wz7Rk1Lv5Tx9Pm2Bc6Hd0Fs4Jg8Ya1Ue5Io9Kz3Wq7Lm\"\n", "Nq3Wz7Rk1Lv5Tx9Pm2Bc6Hd0Fs4Jg8Ya1Ue5Io9Kz3Wq7Lm"},
		{"  db_password: lantern-cobalt-7-orchid-river\n", "lantern-cobalt-7-orchid-river"},
		{"  token: \"Lx4Qp9Wz2Rk7\"\n", "Lx4Qp9Wz2Rk7"},
		{"  secret: walrus-meadow-2024-anvil\n", "walrus-meadow-2024-anvil"},
		{"  password: db-credentials-2024\n", "db-credentials-2024"},
		{"  secretName: 9f2c7a1e5b3d8f604a7c2e9b1d5f3a8c\n", "9f2c7a1e5b3d8f604a7c2e9b1d5f3a8c"},
		{"api_key = \"Qz8Lm3Wv7Rk2.Tx5Pn9Bc4\"\n", "Qz8Lm3Wv7Rk2.Tx5Pn9Bc4"},
		{"  token: Wq3Lz8.Xk2Rm7.Vt9Pn4Bc\n", "Wq3Lz8.Xk2Rm7.Vt9Pn4Bc"},
		{"password = quartz.lemon.harbor.violet.58\n", "quartz.lemon.harbor.violet.58"},
		{"  secret_env: Lm4Wz9Qk2Rv7Tx1\n", "Lm4Wz9Qk2Rv7Tx1"},
		{"SECRET_KEY=Q7_ZK2M_W9XR_4TPL\n", "Q7_ZK2M_W9XR_4TPL"},
		{"  existingSecret: \"Vq2Lz7-Wk4Rx9-Tm1Pb6\"\n", "Vq2Lz7-Wk4Rx9-Tm1Pb6"},
		{"client_secret: \"Bx7Kq2Wz9Lm4.pem\"\n", "Bx7Kq2Wz9Lm4.pem"},
	})
}

// An assignment glued to a colon (a compound key, a prefix in prose)
// is still an assignment.
func TestGeneric_ColonPrefixedAssignmentRedacted(t *testing.T) {
	r := genericRedactor(t)
	assertGenericRedacted(t, r, []genericHit{
		{"db:password=Zx81kQ0vT2mN7pLw", "Zx81kQ0vT2mN7pLw"},
		{"note:api_key=Qm7Wx2Lz9Rk4Vt1Pb6Nc", "Qm7Wx2Lz9Rk4Vt1Pb6Nc"},
		{"prod:secret=Lk3Vz8Wq1Tm6Rx4Pn9", "Lk3Vz8Wq1Tm6Rx4Pn9"},
		{"smtp:password=fjord-pebble-lantern-63 sent", "fjord-pebble-lantern-63"},
		{"redis:auth_token=Wz5Kq2Lm8Rv1Tx7Pb4Hc in config", "Wz5Kq2Lm8Rv1Tx7Pb4Hc"},
		{"Then I set app:client_secret=Tv9Rq4Wz1Lk6Xm3Pb8Nd and restarted.", "Tv9Rq4Wz1Lk6Xm3Pb8Nd"},
		{"ldap:bind:password=Hx2Wq7Lz4Rk9Vm1Tp6", "Hx2Wq7Lz4Rk9Vm1Tp6"},
		{"export CFG=svc:token=Pq8Lz3Wk6Rx1Vm9Tb4", "Pq8Lz3Wk6Rx1Vm9Tb4"},
		{"user:password:Rk4Wz9Lq2Vx7Tm1Pb5", "Rk4Wz9Lq2Vx7Tm1Pb5"},
	})
	assertGenericKept(t, r, []string{
		"see db:password_policy=strict-default for details",
		"note:api_key=${API_KEY}",
		"cfg:token_ttl=3600",
	})
}

// Known limits, pinned so a change to them is deliberate. The entropy
// floor (3.5, inclusive) drops low-entropy secrets: a 10-character
// value scores at most log2(10) ≈ 3.32, and a word passphrase can
// score under the floor. The value must end at a quote, whitespace,
// ';', an escaped newline or the end of input, so a secret closed by
// ')' is missed, colon or not.
func TestGeneric_KnownMisses(t *testing.T) {
	assertGenericKept(t, genericRedactor(t), []string{
		"  password: correct-horse-battery-41\n",
		"PASSWORD=w8Kq2Zr5Lm\n",
		"(password=Mz6Wq1Lk8Rv3Tx5Pn2)",
		"(db:password=Mz6Wq1Lk8Rv3Tx5Pn2)",
	})
}
