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
		// closed by a parenthesis
		{"(password=Mz6Wq1Lk8Rv3Tx5Pn2)", "Mz6Wq1Lk8Rv3Tx5Pn2"},
		{"(db:password=Mz6Wq1Lk8Rv3Tx5Pn2)", "Mz6Wq1Lk8Rv3Tx5Pn2"},
		{"call(token: Mz6Wq1Lk8Rv3Tx5Pn2)", "Mz6Wq1Lk8Rv3Tx5Pn2"},
	})
	assertGenericKept(t, r, []string{
		"see db:password_policy=strict-default for details",
		"note:api_key=${API_KEY}",
		"cfg:token_ttl=3600",
	})
}

// A value that names or points to a secret is not one: a Kubernetes
// Secret name under a name that holds one, a Terraform reference, an
// environment variable name, a file name, a path or resource name.
func TestGeneric_ReferencesKept(t *testing.T) {
	assertGenericKept(t, genericRedactor(t), []string{
		// Helm values
		"  existingSecret: postgresql-credentials-2024\n",
		"auth:\n  existingSecret: \"redis-auth-prod-7\"\n",
		"  existingSecretPasswordKey: postgres-password-1\n",
		"--set auth.existingSecret=mysql-root-creds-v3",
		"    existingSecretKey: admin-password-key-2\n",
		"  existing_secret: keycloak-admin-2025-q1\n",
		"  passwordSecretName: grafana-admin-creds-9\n",
		"  tlsSecretName: ingress-tls-wildcard-2024\n",
		"  userPasswordKey: user-password-v2\n",
		// Kubernetes
		"      secretName: db-credentials-2024\n",
		"  - secretRef:\n      name: app-env-prod-2\n",
		"        secretRef: prod-db-01\n",
		"          secretKeyRef:\n            name: billing-api-creds-3\n            key: api-key\n",
		"{\"secretName\": \"registry-pull-secret-2024\"}",
		"  imagePullSecretName: regcred-europe-west-1\n",
		"kubectl create secret generic app-secrets-2024 --from-literal=mode=prod",
		"secret_name = \"payments-api-key-v4\"\n",
		"  tokenSecretRef: vault-token-ref-2025\n",
		"prod:secret_name=billing-api-creds-3",
		// Terraform
		"  password = var.db_password_v2\n",
		"  master_password = data.aws_secretsmanager_secret_version.db.secret_string\n",
		"  api_key = module.secrets.api_key_value\n",
		"  client_secret = local.oidc_client_secret_2024\n",
		"  token = random_password.bootstrap_token.result\n",
		"  secret_id = aws_secretsmanager_secret.app_credentials_2024.id\n",
		"  auth_token = google_secret_manager_secret_version.redis_auth_v1.secret_data\n",
		// Vault and cloud secret managers
		"  secret_path: secret/data/prod/db-2024\n",
		"vault kv get -field=password secret/apps/billing-2024",
		"VAULT_SECRET_PATH=kv/data/payments/api-key-v3\n",
		"  passwordPath: \"secret/data/postgres/admin-2025\"\n",
		"  secret: projects/1234/secrets/api-key/versions/3\n",
		"  secret_arn: arn:aws:secretsmanager:eu-west-1:123456789012:secret:prod/db-AbCdEf\n",
		"  keyVaultSecretId: https://acme-kv-prod.vault.azure.net/secrets/db-password/7\n",
		"api_key_secret = \"projects/acme-prod-42/secrets/payments-api-key/versions/latest\"\n",
		"  token: ssm:/prod/app/bootstrap-token-v2\n",
		// Environment variable names
		"  password_env: DB_PASSWORD_V2\n",
		"api_key_env = \"PAYMENTS_API_KEY_2024\"\n",
		"  tokenEnvVar: GITLAB_RUNNER_TOKEN_V3\n",
		"export SECRET_VAR_NAME=STRIPE_WEBHOOK_SECRET_V2",
		"password = os.environ[\"DB_PASSWORD_2024\"]\n",
		"  auth_token_variable: SLACK_BOT_TOKEN_PROD\n",
		// File names
		"  api_key_path: key-2024.pem\n",
		"  credentials_file: acme-prod-2024-5f3a9c1b2d4e.json\n",
		"GOOGLE_APPLICATION_CREDENTIALS=/var/run/secrets/gcp/sa-key-2024.json\n",
		"  token_file: bootstrap-token-v2.txt\n",
		"password_file = \"db-password-2025.secret\"\n",
		"  secretFile: ./secrets/client-secret-2024.yaml\n",
		"ssl_key = server-2024-wildcard.key\n",
	})
}

// An ARN's secret name after "secret:" still reads as a secret
// assignment: the rule's match is "secret:rds-master-Q1w2E3", with
// nothing left of the ARN in it, and only the whole line could tell.
func TestGeneric_KnownFalsePositive(t *testing.T) {
	r := genericRedactor(t)
	in := `"password": "arn:aws:secretsmanager:us-east-2:210987654321:secret:rds-master-Q1w2E3"`
	assert.Equal(t, strings.Replace(in, "rds-master-Q1w2E3", "<generic-api-key>", 1), r.Apply(in))
}

// Under a strong secret name (password, passwd, secret, secret_key
// right before the separator) Apply lowers the entropy floor from 3.5
// to 2.0: a 10-character value scores at most log2(10) ≈ 3.32 and a
// word passphrase can score under 3.5. Scan keeps the upstream floor.
func TestGeneric_StrongNameLowersFloor(t *testing.T) {
	r := genericRedactor(t)
	assertGenericRedacted(t, r, []genericHit{
		{"  password: correct-horse-battery-41\n", "correct-horse-battery-41"},
		{"PASSWORD=w8Kq2Zr5Lm\n", "w8Kq2Zr5Lm"},
		{"client_secret: \"k3Wq9Zr2Lm7\"\n", "k3Wq9Zr2Lm7"},
		{"passwd = Hq4Zr8Lm2Wx\n", "Hq4Zr8Lm2Wx"},
		{"  db.secret_key: Hq4Zr8Lm2Wx\n", "Hq4Zr8Lm2Wx"},
		{"(password=Zk3Wq8Lm2Rv)", "Zk3Wq8Lm2Rv"},
	})
	for _, in := range []string{
		"  password: correct-horse-battery-41\n",
		"PASSWORD=w8Kq2Zr5Lm\n",
		"client_secret: \"k3Wq9Zr2Lm7\"\n",
	} {
		assert.Empty(t, r.Scan(in), "Scan keeps the rule floor: %q", in)
	}
	assertGenericKept(t, r, []string{
		// other names keep the rule floor
		"api_key: correct-horse-battery-41\n",
		"token = w8Kq2Zr5Lm\n",
		"  auth: w8Kq2Zr5Lm\n",
		// the name goes on past the strong word
		"  password_hash: w8Kq2Zr5Lm\n",
		"  secretName: w8Kq2Zr5Lm\n",
		"  passwordless: w8Kq2Zr5Lm\n",
		// still below the lowered floor
		"password: aaaabbbbcc\n",
		"password: 1111111111\n",
	})
}

// A value may hold and end with '!': Summer2024! is one value, not a
// value Summer2024 followed by a character that is not a terminator.
func TestGeneric_BangInValues(t *testing.T) {
	r := genericRedactor(t)
	assertGenericRedacted(t, r, []genericHit{
		{"  password: Summer2024!\n", "Summer2024!"},
		{"PASSWORD=Summer2024!!\n", "Summer2024!!"},
		{"api_key = \"Zx81kQ0vT2mN7pLw!\"\n", "Zx81kQ0vT2mN7pLw!"},
		{"secret: Wq7Lz2!Rk9Vt4x\n", "Wq7Lz2!Rk9Vt4x"},
		{"(password=Hunter2024!!)", "Hunter2024!!"},
		{"export DB_PASSWORD='Lantern-Otter-77!'\n", "Lantern-Otter-77!"},
		{"  client_secret: Mz6Wq1Lk8Rv3Tx5Pn2!\n", "Mz6Wq1Lk8Rv3Tx5Pn2!"},
	})
	assert.Empty(t, r.Scan("  password: Summer2024!\n"), "Scan keeps the rule floor")
	assert.NotEmpty(t, r.Scan("api_key = \"Zx81kQ0vT2mN7pLw!\"\n"))
	assertGenericKept(t, r, []string{
		// a value does not start with '!'
		"api_key: !vault-encrypted-value-2024\n",
		"token = !Ref DbPasswordToken\n",
		// a negation or comparison
		"if token != expectedvalue1234 {",
		// a comma still ends nothing
		"f(password=Summer2024!, x)",
		// other names keep the rule floor
		"token: Summer2024!\n",
	})
}

// A value of 7 to 9 characters under a strong name is redacted by the
// companion rule generic-short-secret (the generic rule's value
// minimum stays 10, so it cannot hide the next secret's name, as in
// "Authors","api_key": that 7-character key is no value). The rule's
// floor is 3.5, which no value under 12 characters reaches, so Scan
// finds nothing; the lowered floor of 2.0 applies in redaction.
func TestGeneric_ShortValuesUnderStrongNames(t *testing.T) {
	r := genericRedactor(t)
	const tag = "<generic-short-secret>"
	for _, c := range []genericHit{
		{"PASSWORD=hunter2\n", "hunter2"},
		{"MYAPP_DB_PASSWORD=hunter2 in the shell", "hunter2"},
		{"host=db password=pw-77aa\n", "pw-77aa"},
		{"client_secret: \"Summer24\"\n", "Summer24"},
		{"SECRET_KEY=Zk4Wq7Lm9\n", "Zk4Wq7Lm9"},
		{"  password: Zk4Wq7Lm\n", "Zk4Wq7Lm"},
		{"(password=Zk4Wq7Lm)", "Zk4Wq7Lm"},
		{"'secret' => 'hunter2'", "hunter2"},
		{"  db.passwd: Hq4Zr8L!\n", "Hq4Zr8L!"},
	} {
		assert.Equal(t, strings.Replace(c.in, c.secret, tag, 1), r.Apply(c.in), "%q", c.in)
		assert.Empty(t, r.Scan(c.in), "Scan keeps the rule floor: %q", c.in)
	}
	assertGenericKept(t, r, []string{
		// other names keep the rule floor
		"token = Wq7Lz2Rk\n",
		"api_key: hunter2\n",
		// known limit: under 7 characters
		"password=s3cr3t\n",
		"password: abc123\n",
		// below the lowered floor
		"password: aaaabbbb\n",
		// the name goes on past the strong word
		"  password_hash: Zk4Wq7Lm\n",
		"  secretName: Zk4Wq7Lm\n",
		// references and templates keep the generic rule's allowlists
		"  existingSecret: db-creds\n",
		"password: ${DB_PASS}\n",
		"password: $DB_PASS\n",
	})
}

// The companion rule never takes text the generic rule needs: a 7
// character key name after a keyword-bearing value is not read as a
// value, and a span the generic rule finds is still its own.
func TestGeneric_ShortValueRuleKeepsGenericSpans(t *testing.T) {
	r := genericRedactor(t)
	secret := "Zx9Qm2Lp7Wv4Rt8Kd3Nb6"
	in := `{"supplier":"Organization: Go Authors","api_key":"` + secret + `"}`
	assert.NotContains(t, r.Apply(in), secret)
	in = `withConfigArgs(t, r, "services.mcp.auth.mode=apikey", "services.mcp.auth.apikey.path="+path)`
	assert.Equal(t, strings.Replace(in, "services.mcp.auth.apikey.path=", "<generic-api-key>", 1), r.Apply(in))
	in = "password: Zx81kQ0vT2mN7pLw\n"
	assert.Equal(t, "password: <generic-api-key>\n", r.Apply(in))
}

// passphrase, pwd and pass are names of secrets too: they gate the rule,
// match as names and, as strong names, lower the floor in redaction.
// Bare pass needs a non-letter before it (db_pass, --pass, a line
// start), so bypass and compass are not names.
func TestGeneric_PassphraseNames(t *testing.T) {
	r := genericRedactor(t)
	assertGenericRedacted(t, r, []genericHit{
		{"passphrase: correct-horse-battery-41\n", "correct-horse-battery-41"},
		{"ssh_passphrase = \"Lantern-Otter-77\"\n", "Lantern-Otter-77"},
		{"keyPassphrase: Xk4Wq7Lm9Zr2Tv\n", "Xk4Wq7Lm9Zr2Tv"},
		{"pwd=Xk4Wq7Lm9Zr2\n", "Xk4Wq7Lm9Zr2"},
		{"DB_PWD: Xk4Wq7Lm9Zr2\n", "Xk4Wq7Lm9Zr2"},
		{"db_pass: Xk4Wq7Lm9Zr2\n", "Xk4Wq7Lm9Zr2"},
		{"pass: correct-horse-battery-41\n", "correct-horse-battery-41"},
		{"mysql --user=app --pass=Xk4Wq7Lm9Zr2 db", "Xk4Wq7Lm9Zr2"},
		{"x\n  pass = \"Xk4Wq7Lm9Zr2\"\n", "Xk4Wq7Lm9Zr2"},
	})
	// a short value under them: the companion rule
	for _, c := range []genericHit{
		{"pwd: hunter2\n", "hunter2"},
		{"passphrase: Summer24\n", "Summer24"},
		{"db_pass=hunter2\n", "hunter2"},
	} {
		assert.Equal(t, strings.Replace(c.in, c.secret, "<generic-short-secret>", 1), r.Apply(c.in), "%q", c.in)
		assert.Empty(t, r.Scan(c.in), "%q", c.in)
	}
	// a random value is found by Scan too; the floor of 2.0 is Apply's
	assert.NotEmpty(t, r.Scan("passphrase: Xk4Wq7Lm9Zr2Tv\n"))
	assert.Empty(t, r.Scan("passphrase: correct-horse-battery-41\n"))
	assertGenericKept(t, r, []string{
		// no boundary before pass
		"bypass: Xk4Wq7Lm9Zr2\n",
		"compass = Xk4Wq7Lm9Zr2\n",
		// a value of a tag list, not a name
		"Label string `json:\"label\" jsonschema:\"enum=pass,enum=fail\"`",
		// templates and references
		"passphrase: ${SSH_PASSPHRASE}\n",
		"pwd = var.db_pwd_v2\n",
		// low entropy, below even the lowered floor
		"passphrase: aaaabbbbcc\n",
	})
}

// A value of letters, hyphens, dots and underscores is a name or a word
// by upstream's allowlist; three words or more joined by hyphens under
// a strong name are a passphrase. In redaction the upstream allowlist is
// skipped when the strong-name regex finds the text before the value
// (apply_unless) and a second one keeps one word or two; Scan keeps the
// upstream allowlist.
func TestGeneric_AllLetterPassphrasesUnderStrongNames(t *testing.T) {
	r := genericRedactor(t)
	assertGenericRedacted(t, r, []genericHit{
		{"passphrase: purple-monkey-dishwasher\n", "purple-monkey-dishwasher"},
		{"password: \"purple-monkey-dishwasher\"\n", "purple-monkey-dishwasher"},
		{"  secret = correct-horse-battery-staple\n", "correct-horse-battery-staple"},
		{"client_secret: \"Tangerine-Saddle-Pewter\"\n", "Tangerine-Saddle-Pewter"},
		{"pwd=violet-otter-quarry-ladder-river", "violet-otter-quarry-ladder-river"},
		// accepted false positives: a placeholder under a strong name
		{"  password: your-password-here\n", "your-password-here"},
		{"  secret: fake-secret-must-not-leak\n", "fake-secret-must-not-leak"},
	})
	assert.Empty(t, r.Scan("passphrase: purple-monkey-dishwasher\n"), "Scan keeps the upstream allowlist")
	assertGenericKept(t, r, []string{
		// other names keep the allowlist
		"api_key: purple-monkey-dishwasher\n",
		"token = correct-horse-battery-staple\n",
		"\"Access-Control-Allow-Origin\", \"X-Confirm-Token\"",
		"SandboxDangerFullAccess SandboxMode = \"danger-full-access\"",
		"const confKey = \"conf-key-must-not-leak\"",
		// the name goes on past the strong word
		"  password_policy: purple-monkey-dishwasher\n",
		"  secretName: purple-monkey-dishwasher\n",
		// one word, two, or words joined by '_' or '.': known limits
		"password: changeme\n",
		"password: kit-secret\n",
		"secret: compared in constant time\n",
		"password: violet_otter_quarry_ladder\n",
		"password: Tangerine.Saddle.Pewter\n",
		"pwd = lemonade\n",
		// flags and prefixes
		"\"password\", \"--format\", \"json\"",
		"secret := \"runtime-\" + suffix",
		// templates and the global allowlist
		"password: ${DB_PASSWORD}\n",
		"password: true\n",
	})
}

// Accepted false positives of the lowered floor: a placeholder with
// digits under a password name is redacted, fail closed.
func TestGeneric_StrongNamePlaceholdersRedacted(t *testing.T) {
	assertGenericRedacted(t, genericRedactor(t), []genericHit{
		{"  password: min-8-chars\n", "min-8-chars"},
		{"  password: at-least-12-chars\n", "at-least-12-chars"},
		{"  password: test-password-1\n", "test-password-1"},
		{"  password: password123\n", "password123"},
	})
}

// Known limits, pinned so a change to them is deliberate. The value
// must end at a quote, whitespace, ';', ')', an escaped newline or the
// end of input, so a secret followed by ',' (an argument list) is
// missed.
func TestGeneric_KnownMisses(t *testing.T) {
	assertGenericKept(t, genericRedactor(t), []string{
		"f(api_key=Mz6Wq1Lk8Rv3Tx5Pn2, x)",
	})
}
