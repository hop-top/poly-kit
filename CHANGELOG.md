# Changelog

## [0.5.0-beta.25](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.24...kit/v0.5.0-beta.25) (2026-12-31)

The hop-top team is happy to announce Kit 0.5.0-beta.25. This release includes new features.


### Features

* **time:** civil time package: zones, local time, periods, schedules, distance, parsing ([be950f6](https://github.com/hop-top/poly-kit/commit/be950f6f0c68ea57e5313c60075b65d246c21571))

Full diff: [kit/v0.5.0-beta.24...kit/v0.5.0-beta.25](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.24...kit/v0.5.0-beta.25)

## [0.5.0-beta.24](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.23...kit/v0.5.0-beta.24) (2026-12-18)

The hop-top team is happy to announce Kit 0.5.0-beta.24. This release includes maintenance release with bug fixes.


### Bug Fixes

* **redact:** leave a bare :: unredacted ([e922d7c](https://github.com/hop-top/poly-kit/commit/e922d7c8db2a39efaa3e82af786ceb5b51158593))
* **redact:** redact whole compressed IPv6 addresses ([f0d96a7](https://github.com/hop-top/poly-kit/commit/f0d96a77b2b2f1a74da72b6c9288af1de7b3c282))
* **redact:** widen ipv6 zone id, move ipv6 cases to shared vectors ([bf68f38](https://github.com/hop-top/poly-kit/commit/bf68f3810c15885722d8f2116ef274e67a243372))

Full diff: [kit/v0.5.0-beta.23...kit/v0.5.0-beta.24](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.23...kit/v0.5.0-beta.24)

## [0.5.0-beta.23](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.22...kit/v0.5.0-beta.23) (2026-12-14)

The hop-top team is happy to announce Kit 0.5.0-beta.23. This release includes maintenance release with bug fixes.


### ⚠ BREAKING CHANGES

* **config:** ReloadedPayload.MutableDiff replaced by Changed and Values; ReloadFailedPayload.MutableDiff removed; ReloadFailedPayload. Error is a fixed summary per reason, not the cause text; New returns (*Reloadable[T], error); the reload tag now reads options after a comma, so a tag like reload:"true,<other>" means reloadable (was immutable).

### Bug Fixes

* **config:** keep values out of reload events; add reload validator ([b0dbaa0](https://github.com/hop-top/poly-kit/commit/b0dbaa0bfe73818585f3d3070b77e283a5e45236))
* **config:** resolve config in Load before reload compares ([6cfba64](https://github.com/hop-top/poly-kit/commit/6cfba646ace8afb1cfb2302de1b8cb18980146cb))

Full diff: [kit/v0.5.0-beta.22...kit/v0.5.0-beta.23](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.22...kit/v0.5.0-beta.23)

## [0.5.0-beta.22](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.21...kit/v0.5.0-beta.22) (2026-12-10)

The hop-top team is happy to announce Kit 0.5.0-beta.22. This release includes new features.


### ⚠ BREAKING CHANGES

* **toolspec:** RegisterSpecCommand, EmitManifest and BuildManifest no longer take the schema version argument.

### Features

* **templates:** cli-go reports module version via BuildVersion ([f12a023](https://github.com/hop-top/poly-kit/commit/f12a023d646bf7bd7a98cc2888aba6c0857bc6d8))


### Refactored

* **toolspec:** remove ignored schemaVersion parameter ([fb5bd01](https://github.com/hop-top/poly-kit/commit/fb5bd014f28bbd2074d6b271aaeeb82f30e6213a))

Full diff: [kit/v0.5.0-beta.21...kit/v0.5.0-beta.22](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.21...kit/v0.5.0-beta.22)

## [0.5.0-beta.21](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.20...kit/v0.5.0-beta.21) (2026-12-10)

The hop-top team is happy to announce Kit 0.5.0-beta.21. This release includes new features and bug fixes.


### ⚠ BREAKING CHANGES

* **uxp:** uxp run/resume --config is now --cli-config.
* **init:** none for CLI usage (flag still accepted via root); FlagSet.DryRun and the init-local flag are removed.
* **cli:** spec --format <adapter> is now --dialect <adapter>; uxp run/resume --format is now --output-format; conformance badge --output/-o is now --out.
* **toolspec:** RegisterSpecCommand(root, version, opts...) is now RegisterSpecCommand(root, opts...); same for EmitManifest, BuildManifest, registerSpecCommand, buildManifest.
* **init:** new repos start on next
* **runtime/job:** job lifecycle topics renamed from job.<x> to kit.runtime.job.<x>; subscribers must update.
* **policy:** KIT_POLICY_ROLE and USER no longer yield a principal unless the host passes WithEnvPrincipal; Principal gains Err field.

### Features

* **cli:** guard unrendered stdout under structured --format ([0525791](https://github.com/hop-top/poly-kit/commit/0525791f79a958845d3c60c8422534752dd11bb9))
* **config:** add monotonic config cascade lattice package ([165d786](https://github.com/hop-top/poly-kit/commit/165d786cad1ff34eed7b40c518b0929a2d30604f))
* **conformance:** closed-world JSON assertions ([a8f9bc9](https://github.com/hop-top/poly-kit/commit/a8f9bc949cdc84e8f54ce641f643d58ccab8d9e3))
* **conformance:** keyed prompt answers in harness ([355a6e6](https://github.com/hop-top/poly-kit/commit/355a6e63a9696809547253f33cc1bef3cd68a71a))
* **init:** apply org branch rulesets after push, drop local policy ([54f17a0](https://github.com/hop-top/poly-kit/commit/54f17a08f9ce1de660a22d5ce7d5fb4f64534bc6))
* **init:** new repos start on next ([98bd82b](https://github.com/hop-top/poly-kit/commit/98bd82baf4e178c0ade54aa20cfde22ebc24d6b4))
* **kit:** template command generates an annotated Go command file ([efa5ea1](https://github.com/hop-top/poly-kit/commit/efa5ea1c6361010c9c842c2e4bea08d2c694e322))
* **report:** non-fatal error reporting hook with harness assertions ([aa68ef2](https://github.com/hop-top/poly-kit/commit/aa68ef299f3dead5fd8ab0fce9f335e9420b4968))
* **rs:** bus network streams, dialer side ([51efeb9](https://github.com/hop-top/poly-kit/commit/51efeb98803b5a17d0fde48c6c3a91e7b5001417))
* **rs:** CliResultExt + cli_error_map for adopter errors ([8514237](https://github.com/hop-top/poly-kit/commit/8514237f245d216d5a2a8b20a16dc9ae14f9c60e))
* **rs:** cloudevents wire v2 on the bus network adapter ([f57551b](https://github.com/hop-top/poly-kit/commit/f57551b18eae529ad9f90df42bf863ab30809a2a))
* **rs:** in-process cli::testing helper with outcome assertions ([c87ab92](https://github.com/hop-top/poly-kit/commit/c87ab9214b500dc93fe1e5aede92ee825176bbbd))
* **rs:** typed flag and positional access on Invocation ([6cc79d6](https://github.com/hop-top/poly-kit/commit/6cc79d6ba0c1a011bb190b25928976355aa79876))
* **runtime/job:** rename job.* topics to four-segment form ([b26f3e8](https://github.com/hop-top/poly-kit/commit/b26f3e8ebe4ea884cf17fb41a12d698be7c9b1b5))
* **skills:** map installed kit version to its release tag ([b87eb20](https://github.com/hop-top/poly-kit/commit/b87eb20630234aeec17b2a4ac0dfb1fa47f2a048))
* **toolspec:** kit owns the spec manifest schema version ([5ba245b](https://github.com/hop-top/poly-kit/commit/5ba245b6366dd7fa25ee3d16817aa88bb321022d))


### Bug Fixes

* **bus:** bound TeeBus sink delivery with per-sink queues ([b3d35f5](https://github.com/hop-top/poly-kit/commit/b3d35f5957c871f03b9655ec0409afafee2a4dd2))
* **ci:** scope tests by what they read, not what they link ([760fb01](https://github.com/hop-top/poly-kit/commit/760fb01250ac17f7ec7509e895a7995911b657fa))
* **ci:** sdk/rs extra-files declared twice; guard duplicate json keys ([c77787f](https://github.com/hop-top/poly-kit/commit/c77787f9740fde8eb88dffd75c5e28ae39d71e22))
* **cli:** alias add/delete keep the pinned entry shape ([ec15677](https://github.com/hop-top/poly-kit/commit/ec156770434fcf7bed34d621b1171e986d42b3dc))
* **cli:** alias add/delete render an action field ([95e40e2](https://github.com/hop-top/poly-kit/commit/95e40e25392ebb3c6838ca18f6d0136bc7e814c3))
* **cli:** conformance verify-toolspec uses the root output flags ([eea8f49](https://github.com/hop-top/poly-kit/commit/eea8f490595fb50630276b2ca3fae8efdcd36c16))
* **cli:** kit write verbs and listings honor --format ([e381113](https://github.com/hop-top/poly-kit/commit/e381113bcd8d21161e95f9e6b22ca34cc2fc0d85))
* **cli:** no command redefines the global --format ([2e966d0](https://github.com/hop-top/poly-kit/commit/2e966d010459ad94eaba960417d585408cdde615))
* **cli:** refuse unregistered --format value as usage error ([ac32848](https://github.com/hop-top/poly-kit/commit/ac328480d4ea06327b485d3d6809545b440ec6e2))
* **cli:** render config paths and fixture show through the output renderer ([c41468d](https://github.com/hop-top/poly-kit/commit/c41468d01387311af032ca23379d2bc7a2ec5b58))
* **cli:** replay keeps failure exit code; reused key with other args conflicts ([da2e746](https://github.com/hop-top/poly-kit/commit/da2e746ac71cf19f94c75b0a2e2b4bf637acb562))
* **cli:** resolve --format via ActiveFormat in scope, breaker, stage ([d759a47](https://github.com/hop-top/poly-kit/commit/d759a47806de51f7e0a42c7460bbfbc04e8bfbfa))
* **cli:** resolve version from build info when not stamped ([2b8b204](https://github.com/hop-top/poly-kit/commit/2b8b2046d02597bbb61671165a3d3fe9e0cc0637))
* **cli:** skip root format check for commands owning --format ([46440c0](https://github.com/hop-top/poly-kit/commit/46440c0671afbd330cd3d58d9fb64f5c2a822a25))
* **deps:** bump minimatch to 11.0.10; drop unused osv ignore ([ba709e9](https://github.com/hop-top/poly-kit/commit/ba709e9f416564e58ebbdb97cf688e3a7b8ebd7a))
* **examples:** keep spaced go version in step with the other ports ([d406da3](https://github.com/hop-top/poly-kit/commit/d406da3d27a3f819696eae2fd84b2bf96de0f52d))
* **examples:** report module version for unstamped builds ([bbb001f](https://github.com/hop-top/poly-kit/commit/bbb001f58bbff04f2a60242e92e359fa00a3fe90))
* **init:** augment reads module path from go.mod ([13fc23e](https://github.com/hop-top/poly-kit/commit/13fc23ea7d8d371b0587af1d72c59867677b8f9c))
* **init:** leave marker-less devcontainer.json untouched ([b671105](https://github.com/hop-top/poly-kit/commit/b671105b52ea4500a676d6ebaebaa5e99e860dd7))
* **init:** never shrink existing managed mise.toml langs ([1dff0df](https://github.com/hop-top/poly-kit/commit/1dff0dfdd4f96bd2a7b4944c4448cdb692b3c2b3))
* **init:** read the root --dry-run instead of declaring one ([4a8974b](https://github.com/hop-top/poly-kit/commit/4a8974bdfa5c795e9f105dd91f252cef9fea9f1a))
* **init:** treat tlc already-initialized as noop in augment ([df595dc](https://github.com/hop-top/poly-kit/commit/df595dcc828b1784dbe7aab8977262dcd2b80811))
* **job/durabletask:** claim atomic across processes ([885f0b0](https://github.com/hop-top/poly-kit/commit/885f0b048e85868030b6bf74f63e119979f60a16))
* **notify:** apply ctx deadline to whole smtp conversation ([d7d550b](https://github.com/hop-top/poly-kit/commit/d7d550bd61dbded8c913b9decfc33727c6f93f9b))
* **notify:** keep webhook url out of sink errors ([3241797](https://github.com/hop-top/poly-kit/commit/32417973baeaa57aaf74bba85256b3597ebb2949))
* **policy:** enable CEL list extension ([20fc16f](https://github.com/hop-top/poly-kit/commit/20fc16f4308a16d2af226394296841432e50eca3))
* **policy:** fail closed on env role and resolver errors ([2e8eadd](https://github.com/hop-top/poly-kit/commit/2e8eadd9e51d5e818c08212a766253e1738367d6))
* **ps:** windows-aware IsAlive ([a546b0e](https://github.com/hop-top/poly-kit/commit/a546b0ee5c028cd72ae9ea258e8785dd839cc480))
* **redact:** drop bare-hex sourcegraph form, add bearer header rule ([943ecda](https://github.com/hop-top/poly-kit/commit/943ecda36dab5b5db130bc6175dfaa55d52c97df))
* **secret/openbao:** map KVv2 ErrSecretNotFound to secret.ErrNotFound ([28ffa4f](https://github.com/hop-top/poly-kit/commit/28ffa4f0dfed15f8cfc2f5e6b48a54cdfbd40357))
* **serve:** forward document events to the /events hub ([2d95916](https://github.com/hop-top/poly-kit/commit/2d95916d73fa7657ee4a808d9be6a0e76e45e90a))
* **skillsync:** follow releases in skills.json entry versions ([b8187e4](https://github.com/hop-top/poly-kit/commit/b8187e48e48bbcb105a1e93e06a955f05b4547a8))
* **sqldb:** migrate every declared version, once across processes ([c12e0a4](https://github.com/hop-top/poly-kit/commit/c12e0a47af0f4f4ca3ac28bc691609aaf6449384))
* **toolspec:** carry curation on the kit-manifest output ([703b486](https://github.com/hop-top/poly-kit/commit/703b486ba93131af0ef06832443a9740889c9739))
* **toolspec:** keep schemaVersion parameter, ignored ([b2cf62f](https://github.com/hop-top/poly-kit/commit/b2cf62f24fad09acfb70f83b45f380373cc96d84))
* **toolspec:** type RawJSON as embedded schema in spec output schema ([6afe688](https://github.com/hop-top/poly-kit/commit/6afe68809701cf82e8d6a51f83dc297791673388))
* **upgrade:** match binary name when selecting release asset ([f446499](https://github.com/hop-top/poly-kit/commit/f4464991906b807adda9492c2ef40cca059589de))
* **upgrade:** structured result for upgrade command under --format json|yaml ([efbe09b](https://github.com/hop-top/poly-kit/commit/efbe09b197d7c40ab55da2478681828a61a1fe20))
* **uxp:** rename run/resume --config to --cli-config ([b0c484e](https://github.com/hop-top/poly-kit/commit/b0c484ef4fdba36dee862055a2e11f6e836817b1))

Full diff: [kit/v0.5.0-beta.20...kit/v0.5.0-beta.21](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.20...kit/v0.5.0-beta.21)

## [0.5.0-beta.20](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.19...kit/v0.5.0-beta.20) (2026-12-05)

The hop-top team is happy to announce Kit 0.5.0-beta.20. This release includes maintenance release with bug fixes.


### Bug Fixes

* **mcpsdk:** carry structured data as JSON in the first text block ([1ecb511](https://github.com/hop-top/poly-kit/commit/1ecb5116ac52b36921269d6dff95a5e1886208fc))

Full diff: [kit/v0.5.0-beta.19...kit/v0.5.0-beta.20](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.19...kit/v0.5.0-beta.20)

## [0.5.0-beta.19](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.18...kit/v0.5.0-beta.19) (2026-12-02)

The hop-top team is happy to announce Kit 0.5.0-beta.19. This release includes new features and bug fixes.


### Features

* **authn:** auth.mode session on api, mcp, rpc under the serve guard ([abcdc52](https://github.com/hop-top/poly-kit/commit/abcdc522c0a9001986aa122a020fda2ce19cdf69))
* **authn:** bound a cached key set's staleness during an outage ([d6c410b](https://github.com/hop-top/poly-kit/commit/d6c410b86ba808d98133a312ada63b88c38c069e))
* **authn:** configurable subject claim ([a422823](https://github.com/hop-top/poly-kit/commit/a42282375aa9b8d0e483f0aba5f40c4f6ae0b1cf))
* **authn:** login callback verifies ID token with nonce, maps claims ([290631a](https://github.com/hop-top/poly-kit/commit/290631abd4ec4685aba9f8842828187aca762946))
* **authn:** login start on the PKCE authorize route ([478259a](https://github.com/hop-top/poly-kit/commit/478259ad5806947ddccee390caa467c314cb43c6))
* **authn:** one authenticator chain, session cookie then bearer ([83275c7](https://github.com/hop-top/poly-kit/commit/83275c76dae68e0f0c8a91d56a7f6d13e39bbe82))
* **authn:** server-side sessions on scs, rotation, logout, CSRF ([96086f9](https://github.com/hop-top/poly-kit/commit/96086f9d5be516d31511108752f9ffd586b195cd))
* **authn:** verified claims reach the command surface ([ca86733](https://github.com/hop-top/poly-kit/commit/ca86733f385efe4d5a9bc872ed2d42a7f6f8ba8e))


### Bug Fixes

* **deps:** bump minimatch override to 11.0.8 ([34ac239](https://github.com/hop-top/poly-kit/commit/34ac239b6b51e9007dcd5c219d045488eddc4db2))
* **deps:** pin tar to 7.5.21 in ts sdk ([025a1d9](https://github.com/hop-top/poly-kit/commit/025a1d93c411bf381a80faa2aac21a9a8567a89c))
* **deps:** tar 8.0.5 in ts sdk; port fsdir driver ([419e342](https://github.com/hop-top/poly-kit/commit/419e342136852e8ad323b7c56b72a523025ab4a0))
* **util:** accept compact units after "in" in ParseUntil ([9755bbc](https://github.com/hop-top/poly-kit/commit/9755bbc87e1eac24818923e0f8e5856548712eb8))
* **util:** reject sub-day counts overflowing Duration ([effb00a](https://github.com/hop-top/poly-kit/commit/effb00a4f3cd51b94949eff62a9196e970d2706b))
* **util:** report invalid format for malformed compact "in" forms ([8b61d75](https://github.com/hop-top/poly-kit/commit/8b61d75f7dbd61505443ed0244c4b86b0518e683))

Full diff: [kit/v0.5.0-beta.18...kit/v0.5.0-beta.19](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.18...kit/v0.5.0-beta.19)

## [0.5.0-beta.18](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.17...kit/v0.5.0-beta.18) (2026-12-01)

The hop-top team is happy to announce Kit 0.5.0-beta.18. This release includes new features and bug fixes.


### ⚠ BREAKING CHANGES

* **sdk/ts:** OPENAI_API_KEY and other openai-family hosted keys are no longer sent to a custom endpoint.
* **sdk/ts:** parseURI percent-decodes model and params and rejects repeated base_url/credential params; applyAPIKey escapes the key and accepts keys holding & ? #.
* **sdk/rs:** hosted key (LLM_API_KEY, <SCHEME>_API_KEY) no longer lent to custom endpoints
* **sdk/rs:** parse_uri decodes percent-escapes and errors on malformed escapes and repeated base_url/credential params
* **sdk/py:** hosted key (LLM_API_KEY, <SCHEME>_API_KEY) no longer lent to custom endpoints
* **sdk/py:** parse_uri decodes %XX in model and params; repeated base_url/credential params rejected; apply_api_key no longer refuses keys holding & ? #.
* **ai/llm:** ParseURI decodes %XX in model and params; repeated base_url/credential params rejected.
* **ai/llm:** hosted env key no longer sent to custom endpoint; set api_key or api_key_env for it. llm.Endpoint("openai://m") returns

### Features

* **ai/llm:** decode provider URIs, add typed Spec resolve ([56804fb](https://github.com/hop-top/poly-kit/commit/56804fbb55c4bd389942866b415a88b5f91c3038))
* **ai/llm:** max_retries param for SDK retries ([18b342c](https://github.com/hop-top/poly-kit/commit/18b342c5281cde87d33ed8dc0da0d490f204b0f0))
* **kv:** atomic compare-and-swap and bounded int64 increment ([2118aea](https://github.com/hop-top/poly-kit/commit/2118aead9aee0c3601fd6e0b8b56348a13d217a6))
* **kv:** busy timeout on Config, Go and Python ([e878c89](https://github.com/hop-top/poly-kit/commit/e878c89caea7fd32b35ba779dee12f87b3367b59))
* **redact:** apply-only entropy floor for strong secret names ([da56087](https://github.com/hop-top/poly-kit/commit/da5608724006000746d405a2ccb42a6ff641503e))
* **sdk/py:** decode provider URIs, add typed Spec ([f8b993b](https://github.com/hop-top/poly-kit/commit/f8b993b4668a0fd43973b28e5c5f577cd77f88f8))
* **sdk/py:** kv compare-and-swap and bounded int64 increment ([b86d2db](https://github.com/hop-top/poly-kit/commit/b86d2db11a41895b954b93ea8855381d000fd986))
* **sdk/py:** kv port on sqldb, cross-language kv gate ([795bf03](https://github.com/hop-top/poly-kit/commit/795bf03a0edb3db2d82140cd8f337a750a4faa5c))
* **sdk/rs:** decode provider URIs, add typed Spec ([8bf4c14](https://github.com/hop-top/poly-kit/commit/8bf4c147dd4bae9a38f5c321e422f788414948a3))
* **sdk/rs:** max_retries from llm.yaml ([2e5cfee](https://github.com/hop-top/poly-kit/commit/2e5cfee35acd66e3fd513300366bd089efde2db1))
* **sdk/ts:** decode provider URIs, add typed Spec ([e9d7092](https://github.com/hop-top/poly-kit/commit/e9d709259be9ac3c592f93aa96b1bb83e99dbaa2))


### Bug Fixes

* **ai/llm:** bind hosted key to default endpoint ([299dd65](https://github.com/hop-top/poly-kit/commit/299dd6517ab39a5c6443cd61a4c518c51fc074ba))
* **ai/llm:** ollama finish reason + error body ([e8ab1fc](https://github.com/hop-top/poly-kit/commit/e8ab1fcef77f2a5b192c063e2052a78a2b192cba))
* **deps:** cross-spawn 7.1.0 for GHSA-ghv9-86vm-4v8m ([945dac1](https://github.com/hop-top/poly-kit/commit/945dac12988785f381ec53fef262cd6ff404224e))
* **kv:** badger most negative ttl no longer lives forever ([fd0f543](https://github.com/hop-top/poly-kit/commit/fd0f543b4d696672b4836335f183265095db63ea))
* **kv:** memory ttl of zero or less stores entry already expired ([4cd323a](https://github.com/hop-top/poly-kit/commit/4cd323aed409c8ebfe71cbdd32474b74de7cf3e6))
* **kv:** sqlite store queues in-process writers ([689a998](https://github.com/hop-top/poly-kit/commit/689a99817c7cfcace75c90574b50ccc66320c5f1))
* **redact:** generic key keeps values that name a secret ([0ca7cd1](https://github.com/hop-top/poly-kit/commit/0ca7cd1e3f90e026e1b839bfc36893470938daf5))
* **redact:** generic key value ends at a closing parenthesis ([7b5286b](https://github.com/hop-top/poly-kit/commit/7b5286b8a540b71d88f36d5ab8d9b0e921310761))
* **redact:** generic key value may hold and end with '!' ([092b7b2](https://github.com/hop-top/poly-kit/commit/092b7b22b77f00487a8b9146bb3ce46b729e4644))
* **redact:** passphrase, pwd and pass are secret names ([384dea1](https://github.com/hop-top/poly-kit/commit/384dea1f8b6239f15c63f577405a1d50267e0024))
* **redact:** redact 7-9 character values under strong secret names ([9e9f87d](https://github.com/hop-top/poly-kit/commit/9e9f87d4fbfd4ab8de602536a443aeef23375cc6))
* **redact:** three-word passphrases under strong names are redacted ([8594375](https://github.com/hop-top/poly-kit/commit/8594375c5360ecad6f7053759d699441b65f7242))
* **sdk/py:** bind openai-family hosted key to default endpoint ([d73d12d](https://github.com/hop-top/poly-kit/commit/d73d12dbc3bf0d36b783bf7e4a363541fdee8b4e))
* **sdk/py:** kv open outwaits a short busy timeout ([704f12b](https://github.com/hop-top/poly-kit/commit/704f12b4045d6815e306a31fd83a22f5552bdb65))
* **sdk/py:** kv positive ttl always expires, non-finite ttl refused ([989719d](https://github.com/hop-top/poly-kit/commit/989719dd1ea0143a7635c6c13f0d487b965dfa4d))
* **sdk/py:** sqldb migrate outwaits a short busy timeout ([03c4b8b](https://github.com/hop-top/poly-kit/commit/03c4b8be713d6d76ed3e0198e6eb34caac6e10a9))
* **sdk/py:** sqldb open outwaits a short busy timeout ([ccc4df3](https://github.com/hop-top/poly-kit/commit/ccc4df33f863c36b0fbcdba360c62095d7d65ae6))
* **sdk/rs:** bind openai-family hosted key to default endpoint ([08298a5](https://github.com/hop-top/poly-kit/commit/08298a52d747b8547d47234be4a587abd9a08b37))
* **sdk/ts:** bind openai-family hosted key to default endpoint ([71b15a3](https://github.com/hop-top/poly-kit/commit/71b15a3305824d37e9b3b7583c8d23f2f1f5fdb7))
* **storage:** sqldb.Migrate outwaits a short busy timeout ([12132ae](https://github.com/hop-top/poly-kit/commit/12132aec48180cfbcb41dc962d3591a99b2c41ad))
* **storage:** sqldb.Open outwaits a short busy timeout ([4be8e61](https://github.com/hop-top/poly-kit/commit/4be8e61efeacda355c6da570408f5777400d2634))

Full diff: [kit/v0.5.0-beta.17...kit/v0.5.0-beta.18](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.17...kit/v0.5.0-beta.18)

## [0.5.0-beta.17](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.16...kit/v0.5.0-beta.17) (2026-11-28)

The hop-top team is happy to announce Kit 0.5.0-beta.17. This release includes new features and bug fixes.


### ⚠ BREAKING CHANGES

* **py:** a failed up restores the backup instead of being left applied
* **upgrade:** a failed up restores the backup instead of being left applied
* **upgrade:** ErrBackupUnsupported and ErrNotRestored instead of silent no-op restore
* **upgrade:** record the version after each applied migration

### Features

* **cli:** build core/config Options from cli.Config ([d56e029](https://github.com/hop-top/poly-kit/commit/d56e029ec4594276d00b66b9c718db7e4d5b1745))
* **cli:** legacy user config paths on root config ([d46f803](https://github.com/hop-top/poly-kit/commit/d46f803d1b6820e002d3e3d1ccbf5c8606eaa452))
* **config:** legacy user config paths ([da3c3ae](https://github.com/hop-top/poly-kit/commit/da3c3ae9f78f2be13b4b91d32b1cc8d7ac31cef7))
* **php:** upgrade Migrator, ConfigFile and FsDir drivers ([e33633f](https://github.com/hop-top/poly-kit/commit/e33633fdb6ee27c50cdb1cb3e753ed5fdf390cff))
* **php:** upgrade namespace, document migrator, conformance runner ([3d56b55](https://github.com/hop-top/poly-kit/commit/3d56b55026c280e0834f7cd33def6423ce52e5d5))
* **php:** upgrade sqlite and postgres drivers over PDO ([8e32451](https://github.com/hop-top/poly-kit/commit/8e324518b6fa2f96091935f11d76c8919b1be413))
* **py:** configfile and fsdir upgrade drivers ([b3fde9a](https://github.com/hop-top/poly-kit/commit/b3fde9a6a227136fd52de1790b7df83aff53061f))
* **py:** upgrade Migrator, driver protocol, migrator.json runner ([f534456](https://github.com/hop-top/poly-kit/commit/f534456c6cb22a44028eebe9cda708d65ef3075c))
* **py:** upgrade package with lenient semver, registry, document migrator ([5f7ae35](https://github.com/hop-top/poly-kit/commit/5f7ae35efa575863fa3d3f26c82f11413330bf5b))
* **py:** upgrade postgres driver over DB-API connections ([373ad22](https://github.com/hop-top/poly-kit/commit/373ad2222a52aa136fd2f567062496b28927763a))
* **py:** upgrade sqlite driver over a path or a DB-API connection ([50c78bd](https://github.com/hop-top/poly-kit/commit/50c78bd8b2bf150d7001afac668e986f8c43aeff))
* **redact:** PII validators, WithValidator hook, LoadPresidioReader ([793ffa8](https://github.com/hop-top/poly-kit/commit/793ffa84a37347ed2aafc0355e174708bf01ebab))
* **rs:** postgres upgrade driver over a caller-provided client ([b872e89](https://github.com/hop-top/poly-kit/commit/b872e89181492999d933b092a365901674191ae2))
* **rs:** sqlite and fsdir upgrade drivers ([70ab92d](https://github.com/hop-top/poly-kit/commit/70ab92d84b4d47b280e7a95db2b1b7e40b2052af))
* **skills:** each skill states the release it expects and how to update itself ([431e0a2](https://github.com/hop-top/poly-kit/commit/431e0a27d5ff943f7f961b28157fb29cc066a3d2))
* **skills:** hop-top-kit router skill ([367ef08](https://github.com/hop-top/poly-kit/commit/367ef08e5afd33c88ab08dcb53f52ae59633033e))
* **skills:** hop-top-kit-go skill ([aa43a2d](https://github.com/hop-top/poly-kit/commit/aa43a2d45791abeb2c762f83a6733e75897a4e54))
* **skills:** hop-top-kit-php skill ([eb84e1d](https://github.com/hop-top/poly-kit/commit/eb84e1dc440b29848b7c372adb3a57323f5e779e))
* **skills:** hop-top-kit-py skill ([40d51c8](https://github.com/hop-top/poly-kit/commit/40d51c8ec7828648836305ae291780fc3f6b3f7a))
* **skills:** hop-top-kit-rs skill ([f6f83fa](https://github.com/hop-top/poly-kit/commit/f6f83fa48c555b2a6da2e683dd4f3df5179c9541))
* **skills:** hop-top-kit-ts skill ([46380e4](https://github.com/hop-top/poly-kit/commit/46380e40f0d781d9a67180f607a7e93a67925261))
* **skills:** probed install and update commands per channel ([fcfea33](https://github.com/hop-top/poly-kit/commit/fcfea3387bf3bd7f029ed35db462d3bb50e99016))
* **tools:** skillsync generates skill content and channel metadata from the parity page ([a01df94](https://github.com/hop-top/poly-kit/commit/a01df945848581df9664c091e3ae2d29a7b1032c))
* **tools:** skillsync lint for skill layout, caps, links and versions ([429aba9](https://github.com/hop-top/poly-kit/commit/429aba9bd428725f40d23c6243cba904accdc32f))
* **ts:** configfile, fsdir and sqlite upgrade drivers ([bab92c8](https://github.com/hop-top/poly-kit/commit/bab92c8fcfb23329776040da52dd5b5cd3e91ef2))
* **ts:** postgres upgrade driver over a caller-provided pg client ([d9b713c](https://github.com/hop-top/poly-kit/commit/d9b713c316ec1bf6c76157349f621f918d32966a))
* **ts:** upgrade Migrator with baseline, lock, per-step versions, unsupported backup ([5a556d0](https://github.com/hop-top/poly-kit/commit/5a556d0fa4da8a47dc38b708931d53c6cae9fdfd))
* **ts:** upgrade module with lenient semver, registry, document migrator ([632918c](https://github.com/hop-top/poly-kit/commit/632918cd4d1c095e6eab93b7193205dda775b9d3))
* **upgrade:** baseline for stores with no recorded version ([0246c74](https://github.com/hop-top/poly-kit/commit/0246c7429935e9993d93d81585ad78194635ece0))
* **upgrade:** driver lock held for the whole run ([b34aad3](https://github.com/hop-top/poly-kit/commit/b34aad344a9c93428196b9e05d4421d6cc10456b))
* **upgrade:** ErrBackupUnsupported and ErrNotRestored instead of silent no-op restore ([8ed605a](https://github.com/hop-top/poly-kit/commit/8ed605a18c49550c5fc3d1eb63baa6f17a477cc4))
* **upgrade:** postgres driver over caller-provided *sql.DB ([7981b4c](https://github.com/hop-top/poly-kit/commit/7981b4c97af627475d6d72e17a48e6a09df3ec76))
* **upgrade:** record the version after each applied migration ([391739e](https://github.com/hop-top/poly-kit/commit/391739ec30090e16e03a35cc1978ca7feb26251c))
* **upgrade:** rollback_latest takes the driver lock ([343ed05](https://github.com/hop-top/poly-kit/commit/343ed05846c87dced6cd180ccaff8d116b75c5ed))
* **upgrade:** sqlite driver takes a handle, WAL-safe backup, file lock ([b8b7335](https://github.com/hop-top/poly-kit/commit/b8b7335ccf91a5c02a31f4416ac72c2214a8d44c))
* **upgrade:** tidb driver takes caller handle, locks with GET_LOCK ([74ac5a5](https://github.com/hop-top/poly-kit/commit/74ac5a5309e13121d2f7f370bb74d14caf33b7f7))


### Bug Fixes

* **cli:** drop root go.mod replace so go install kit works ([44394d8](https://github.com/hop-top/poly-kit/commit/44394d876504c9245f81b4d64531d746f67eabc3))
* **cli:** guard background probe fd and build tags ([b1f1857](https://github.com/hop-top/poly-kit/commit/b1f185747f962f92c7e9b10f6d7fe6787cd4648a))
* **cli:** keep command help free of work references ([3f666c3](https://github.com/hop-top/poly-kit/commit/3f666c3c878f82032aab73523826f70e7dac179d))
* **cli:** query terminal background once ([8f40109](https://github.com/hop-top/poly-kit/commit/8f40109ddd3cf80aeae177f8006e22c427269528))
* **py:** a failed up restores the backup instead of being left applied ([2c13c66](https://github.com/hop-top/poly-kit/commit/2c13c663d9712c6537f5decd8347e7b3e670f5ce))
* **skills:** descriptions on one frontmatter line ([cc7f856](https://github.com/hop-top/poly-kit/commit/cc7f8560981c0c639543b92e875a654e137ddc22))
* **skills:** docs links follow the poly-kit default branch ([91c472f](https://github.com/hop-top/poly-kit/commit/91c472f2a7ef5c8b5a6e895cc3161c57838ac641))
* **ts:** export uri, wizard, bus subpaths ([28623e1](https://github.com/hop-top/poly-kit/commit/28623e1f82376fb9d5397ecfa2ef25f6689d217a))
* **upgrade:** a failed up restores the backup instead of being left applied ([1efa643](https://github.com/hop-top/poly-kit/commit/1efa6430458ace06adadf9f4195a6961c5bcc535))
* **upgrade:** fsdir backup refuses symlinks and special files ([6b383ab](https://github.com/hop-top/poly-kit/commit/6b383abcdc75a870a77b20b89851639fd8e2da18))
* **upgrade:** tidb lock never leaves a server-side wait behind on cancel ([93fe0fa](https://github.com/hop-top/poly-kit/commit/93fe0fa9d41cb08e0e5bccdf80e3a563c8274b09))

Full diff: [kit/v0.5.0-beta.16...kit/v0.5.0-beta.17](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.16...kit/v0.5.0-beta.17)

## [0.5.0-beta.16](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.15...kit/v0.5.0-beta.16) (2026-11-20)

The hop-top team is happy to announce Kit 0.5.0-beta.16. This release includes maintenance release with bug fixes.


### Bug Fixes

* **job:** poller no longer logs own shutdown at error ([407b3d5](https://github.com/hop-top/poly-kit/commit/407b3d50c0bb49b46405e97574627c0839651fd0))
* **redact:** token boundary and structure checks for digit rules ([3c9af04](https://github.com/hop-top/poly-kit/commit/3c9af045baf50d18d9006052449cf55bc9171452))
* **redact:** validate credit-card matches with Luhn and token boundary ([a6c1ec7](https://github.com/hop-top/poly-kit/commit/a6c1ec702e6c5fa01a28f9a19fbb1b165bda7c1b))

Full diff: [kit/v0.5.0-beta.15...kit/v0.5.0-beta.16](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.15...kit/v0.5.0-beta.16)

## [0.5.0-beta.15](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.14...kit/v0.5.0-beta.15) (2026-11-20)

The hop-top team is happy to announce Kit 0.5.0-beta.15. This release includes new features and bug fixes.


### Features

* **ai/judge/eval:** replay recorded cases through two judges ([161b28a](https://github.com/hop-top/poly-kit/commit/161b28a80c9512ec88673c655ad190126c8ba544))
* **ai/judge/jev:** Jev backend over OpenRouter systemone ([c2b4a6b](https://github.com/hop-top/poly-kit/commit/c2b4a6b6d93a40e97eee8417ce752b0d615af768))
* **ai/judge/llmjudge:** BoxFormat for local VLM grounding conventions ([11917ca](https://github.com/hop-top/poly-kit/commit/11917cac977aee018de1b0d9bc044dc4c3cb0ef3))
* **ai/judge/llmjudge:** logprobs scoring mode ([fa66e37](https://github.com/hop-top/poly-kit/commit/fa66e37a5e25d33297c81efd4baa8b91a59d2fa0))
* **ai/judge:** visual grounding kind (preview) ([2e190d9](https://github.com/hop-top/poly-kit/commit/2e190d9e8410f0becf9e7312e03c83dd855b093e))
* **ai/llm:** add strategy pkg: self-consistency, vote, best-of-n, cascade ([6615562](https://github.com/hop-top/poly-kit/commit/6615562517fb04e2a04a7d284fa9767d0c5c360e))
* **ai/llm:** llmxrr test-only model-call cassette transport ([750efa5](https://github.com/hop-top/poly-kit/commit/750efa516d8bcf0cb7c448cad1f26efd1a936cab))
* **cmdmeta:** kit/long-running annotation ([3fe3cc5](https://github.com/hop-top/poly-kit/commit/3fe3cc51a27f4a802c810468cd5cfd3996b6ce77))
* **config:** path-typed keys, per-key origin, map dst deep merge ([ba080b1](https://github.com/hop-top/poly-kit/commit/ba080b165aa79f0bf5b258100340e432ad4c88f1))
* **config:** project-layer restrictions option ([60564fc](https://github.com/hop-top/poly-kit/commit/60564fcb2bc0a72bb6b8afa6441c60944d6f664f))
* **judge:** Batch helper + judgetest fake ([6fde149](https://github.com/hop-top/poly-kit/commit/6fde149b191d01309b4e3dbf8dd93f135101f039))
* **judge:** calibrate temperature + Platt ([10e9f84](https://github.com/hop-top/poly-kit/commit/10e9f84883c9b0211d61b46aa5a8546ec3207f02))
* **judge:** core types, Validate, ScoreEV ([2e1af58](https://github.com/hop-top/poly-kit/commit/2e1af58a85b3e3d2b073899f56e506075217a44e))
* **judge:** llmjudge backend, verbalized probs + votes ([2d6a0d5](https://github.com/hop-top/poly-kit/commit/2d6a0d5ce60f8ddba7bbfbbebb025a3d397deb5b))
* **llm:** adapters send through caller transport ([eb40b25](https://github.com/hop-top/poly-kit/commit/eb40b25bb248e27c9e5e81b49e03508e91babd26))
* **llm:** anthropic native output_config.format ([fe666e0](https://github.com/hop-top/poly-kit/commit/fe666e0b94c6a2714230d6a6fbd9e5471270d505))
* **llm:** Endpoint, EndpointLocality, LocalOnly ([99ca7b5](https://github.com/hop-top/poly-kit/commit/99ca7b559e53b6ea1f1d3779fb5864a64b14ae47))
* **llm:** google responseMimeType + responseJsonSchema ([36e5fc2](https://github.com/hop-top/poly-kit/commit/36e5fc2fad7e81189d7c80be58c455f3b1c6aa08))
* **llm:** log-probabilities on ollama and openai ([2c04e9c](https://github.com/hop-top/poly-kit/commit/2c04e9c16c9453342a14ca36c69913c72ce3917b))
* **llm:** ollama sends ResponseFormat as format ([983e5a8](https://github.com/hop-top/poly-kit/commit/983e5a838d33df0995ec5f871052a734535805f2))
* **llm:** openai json_schema response_format ([886f6ca](https://github.com/hop-top/poly-kit/commit/886f6ca7cdd6f3edb1b627af23a19d3dc01e9ab2))
* **llm:** PriceOf price lookup from aim catalog cache ([981270f](https://github.com/hop-top/poly-kit/commit/981270fcca499b356afef9fed70611e24f10f241))
* **llm:** routellm refuses ResponseFormat ([6e6082f](https://github.com/hop-top/poly-kit/commit/6e6082f957291a8325c2d987e86b0c8a0d10e742))
* **llm:** structured output core, schema validation, repair loop ([0e13fb2](https://github.com/hop-top/poly-kit/commit/0e13fb24c18da8bf62fae75624c8776ca3927253))
* **llm:** WithTransport resolve option, ResolvedConfig.Transport, HTTPClient ([de917bc](https://github.com/hop-top/poly-kit/commit/de917bcdb5ee2be51671d39e70d3aa6ea06ddf12))
* **prompt:** versioned templates, patterns, techniques, fragments, schema DSL ([db41da8](https://github.com/hop-top/poly-kit/commit/db41da82518e1cb245ee1eb39f71311040161587))
* **secret/ref:** resolve op:// and secret:NAME references in config values ([6d4b7dd](https://github.com/hop-top/poly-kit/commit/6d4b7dd362b4a9aba505afcc50d02d342713b499))
* **service:** api listens on unix socket; optional dek surface ([5306fd5](https://github.com/hop-top/poly-kit/commit/5306fd583b23ead346a50bbcd3dbc10761932303))
* **service:** dek hello passes auth guard ([b650bb3](https://github.com/hop-top/poly-kit/commit/b650bb36855e4d49655e2d673a62a239e5ff4ccf))
* **service:** extra-surface hook for the api service ([9c2dd93](https://github.com/hop-top/poly-kit/commit/9c2dd9366af4177b7b9a27fcb9b7ddaede4ba66a))
* **transport/api:** unix socket listen address ([e97d2e4](https://github.com/hop-top/poly-kit/commit/e97d2e4a6c8691c02a6930237921438296079f75))
* **transport/dek:** capability manifest and invoke from reflected commands ([09efec8](https://github.com/hop-top/poly-kit/commit/09efec84420373763a9ba8ce0e5ab8a85751e3ea))
* **transport/dek:** whoami, plans apply, jobs ([50f2e23](https://github.com/hop-top/poly-kit/commit/50f2e232b3af3e9c36a34c1fbb79d9bdcb54d123))


### Bug Fixes

* **ai/judge/calibrate:** Fit floors zero-prob true labels instead of rejecting ([9eaa26d](https://github.com/hop-top/poly-kit/commit/9eaa26dcdf9968a8e96845070848b434f3a7c348))
* **ai/judge/jev:** drop llm/openai blank import; resolve key in-package ([276efdd](https://github.com/hop-top/poly-kit/commit/276efdd425d8f88a6722843a9d3ce1990a608045))
* **ai/llm/llmxrr:** keep logprob tokens when scrubbing ([e3c5b68](https://github.com/hop-top/poly-kit/commit/e3c5b68aae970a776da26b8cef0ec54161b24a8e))
* **config:** project rules fail closed on non-string keys ([53a15bf](https://github.com/hop-top/poly-kit/commit/53a15bf7ef56a82b38f5eec0a2933da4dad3dd0e))
* **config:** project rules match case-folded key path ([7cf2bc3](https://github.com/hop-top/poly-kit/commit/7cf2bc3e1f276540b83a0d95d31f6df58164bd77))
* **init:** cli-go CI callers satisfy hop-top/.github contracts ([41d9436](https://github.com/hop-top/poly-kit/commit/41d9436d7d177f12547f41d1ecdfc7d41c4f4aad))
* **job/durabletask:** typeid job ids; add Prune for finished jobs ([dc9ec7e](https://github.com/hop-top/poly-kit/commit/dc9ec7e17750a7f93f16e12050c59ca070993b2d))
* **llm:** *.local not local by default ([d302aa0](https://github.com/hop-top/poly-kit/commit/d302aa046b43cc44a46f9a9921f974bc036cb594))
* **storage:** sqldb.Open retries busy during first WAL switch ([183253c](https://github.com/hop-top/poly-kit/commit/183253c787880db9ff00dc9a4c588b908dea92e6))
* **templates:** shared dependabot github-actions entry stays lib.sh's ([eb6de75](https://github.com/hop-top/poly-kit/commit/eb6de758ea679bace31ae74cb7bfa1fbc7168226))

Full diff: [kit/v0.5.0-beta.14...kit/v0.5.0-beta.15](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.14...kit/v0.5.0-beta.15)

## [0.5.0-beta.14](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.13...kit/v0.5.0-beta.14) (2026-11-16)

The hop-top team is happy to announce Kit 0.5.0-beta.14. This release includes maintenance release with bug fixes.


### Bug Fixes

* **output:** whole table cells off-tty; id columns never ellipsized ([29c8a68](https://github.com/hop-top/poly-kit/commit/29c8a687885e2af2e5a94333ca075d3b07f2c4ce))

Full diff: [kit/v0.5.0-beta.13...kit/v0.5.0-beta.14](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.13...kit/v0.5.0-beta.14)

## [0.5.0-beta.13](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.12...kit/v0.5.0-beta.13) (2026-11-16)

The hop-top team is happy to announce Kit 0.5.0-beta.13. This release includes maintenance release with bug fixes.


### Bug Fixes

* **cmdsurface:** emit --flag=false for caller-set false bools ([77cbf2e](https://github.com/hop-top/poly-kit/commit/77cbf2e1293919cc278f27092a3f14b2360116ef))

Full diff: [kit/v0.5.0-beta.12...kit/v0.5.0-beta.13](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.12...kit/v0.5.0-beta.13)

## [0.5.0-beta.12](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.11...kit/v0.5.0-beta.12) (2026-11-16)

The hop-top team is happy to announce Kit 0.5.0-beta.12. This release includes maintenance release with bug fixes.


### Bug Fixes

* **output:** truncate table cells with ellipsis instead of dropping columns ([d8f48e5](https://github.com/hop-top/poly-kit/commit/d8f48e51325325cacf7cceb7737bc72c777b2654))

Full diff: [kit/v0.5.0-beta.11...kit/v0.5.0-beta.12](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.11...kit/v0.5.0-beta.12)

## [0.5.0-beta.11](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.10...kit/v0.5.0-beta.11) (2026-11-15)

The hop-top team is happy to announce Kit 0.5.0-beta.11. This release includes new features.


### Features

* **cli:** add degraded status section value ([7edc3cd](https://github.com/hop-top/poly-kit/commit/7edc3cd4c4a4c19bf3f92c08386f543139e8d6b7))

Full diff: [kit/v0.5.0-beta.10...kit/v0.5.0-beta.11](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.10...kit/v0.5.0-beta.11)

## [0.5.0-beta.10](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.9...kit/v0.5.0-beta.10) (2026-11-15)

The hop-top team is happy to announce Kit 0.5.0-beta.10. This release includes maintenance release with bug fixes.


### Bug Fixes

* **serve:** treat clean pre-ready Start return on canceled run as cancel ([9f111d2](https://github.com/hop-top/poly-kit/commit/9f111d20565dcd37076c70d6a18c9c74aabb24df))

Full diff: [kit/v0.5.0-beta.9...kit/v0.5.0-beta.10](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.9...kit/v0.5.0-beta.10)

## [0.5.0-beta.9](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.8...kit/v0.5.0-beta.9) (2026-11-15)

The hop-top team is happy to announce Kit 0.5.0-beta.9. This release includes new features and bug fixes.


### Features

* **engine-php:** Collection fork/merge/prune/abandon ([6e0ff7a](https://github.com/hop-top/poly-kit/commit/6e0ff7a8e11d99f8b7d6996dff557ec6e7cca512))
* **engine-php:** events() WebSocket stream ([be06974](https://github.com/hop-top/poly-kit/commit/be069740123c4b14ccad48ccad4bb86bd7b6b0d2))
* **engine-rs:** Collection fork/merge/prune/abandon ([d155f3b](https://github.com/hop-top/poly-kit/commit/d155f3b15602eed9a3e08fb65d7f711af1b36880))
* **secret:** Source.TokenWithIdentity returns envelope User/AuthzID ([1a097df](https://github.com/hop-top/poly-kit/commit/1a097df6f004606df13d32e6d21f433b4e6b66a7))


### Bug Fixes

* **engine-py:** speak subscribe/message frames on /events ([2b1b793](https://github.com/hop-top/poly-kit/commit/2b1b79350bd8ac6f62c0e3d4a0224f71cb2a8232))
* **engine-rs:** speak subscribe/message frames on /events ([2c5e545](https://github.com/hop-top/poly-kit/commit/2c5e545dacf3e6d82a50646a7dcf5184aa10c933))
* **engine-ts:** abandon tolerates empty 200 body ([f9cffee](https://github.com/hop-top/poly-kit/commit/f9cffee641a7b5d7a6fd0d2d746588c8476ef486))
* **engine-ts:** speak subscribe/message frames on /events ([588f93f](https://github.com/hop-top/poly-kit/commit/588f93f9fa0b3a4929557d67c3f8abd781ea3916))
* **secret:** stamp minted token expiry from WithClock ([353a041](https://github.com/hop-top/poly-kit/commit/353a041ab1d7868f599a68c89cfd871f57890aed))
* **serve:** emit stopped from ordered stop on canceled run ([150fa30](https://github.com/hop-top/poly-kit/commit/150fa308d587de48ca33548262582519ed41bb0b))
* **store:** queue in-process sqlite writers before BEGIN IMMEDIATE ([b04b704](https://github.com/hop-top/poly-kit/commit/b04b704f699be38be253a124b83ce37f582dee2d))

Full diff: [kit/v0.5.0-beta.8...kit/v0.5.0-beta.9](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.8...kit/v0.5.0-beta.9)

## [0.5.0-beta.8](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.7...kit/v0.5.0-beta.8) (2026-11-15)

The hop-top team is happy to announce Kit 0.5.0-beta.8. This release includes new features and bug fixes.


### Features

* **cli:** AuthIntrospector over OAuth token sources ([e1dab4a](https://github.com/hop-top/poly-kit/commit/e1dab4af04484ad94e1b3ffe6f2f692a022937c2))
* **cmdsurface:** PKCE authorization code flow and loopback login ([3111bd8](https://github.com/hop-top/poly-kit/commit/3111bd86a5dc71f56065206bb9bf4869e6b85de4))
* **contracts:** add i18n-v1 catalog, fallback, plural corpus ([5af0403](https://github.com/hop-top/poly-kit/commit/5af04039b1bd040fc1212fd40ae091e18d55bd1a))
* **contracts:** i18n-v1 catalog format version 1 ([fa0fdc6](https://github.com/hop-top/poly-kit/commit/fa0fdc6cbbd7d1c7bf0ce2f5d8febf6ff572eb32))
* **contracts:** i18n-v1 on MessageFormat 2, vendored suite, CLDR vectors ([1364ffe](https://github.com/hop-top/poly-kit/commit/1364ffe19f41950d9b65cb369768bf44c1600471))
* **engine-php:** Collection module + CollectionQuery ([8185ea6](https://github.com/hop-top/poly-kit/commit/8185ea6bb02098530be8e29843523e14d63c8fb4))
* **engine-php:** KitEngine spawn/connect/stop + sync/peers/identity clients ([d17b2d7](https://github.com/hop-top/poly-kit/commit/d17b2d78c2a8a2cf6c9b68abd5a0b377b5401cbc))
* **engine-php:** scaffold php-kit-engine package ([149d002](https://github.com/hop-top/poly-kit/commit/149d0027a692722c929a5a2fe7e2ed353806a13a))
* **engine-rs:** generic Collection&lt;T&gt; CRUD, history, revert, branches ([0839b0a](https://github.com/hop-top/poly-kit/commit/0839b0a7660326717d84549061836eeacd974375))
* **engine-rs:** kit serve lifecycle + sync/peers/identity/events clients ([c5262fb](https://github.com/hop-top/poly-kit/commit/c5262fbb3a8afda571a3c0a86e873eef27ba4d49))
* **engine-rs:** scaffold rust engine sdk crate ([5c57a82](https://github.com/hop-top/poly-kit/commit/5c57a823a471249586888c2df3786c3e4401b864))
* **secret/oauth:** OAuth 2 token source over secret stores ([a2be28a](https://github.com/hop-top/poly-kit/commit/a2be28a7c90d7c68b4d9b29171eae97a7784b4b9))
* **secret:** writability declaration and atomic file writes ([0504f4a](https://github.com/hop-top/poly-kit/commit/0504f4ae15a09b76f1ff5d0ffbced292ebeef5d9))


### Bug Fixes

* **cmdsurface:** repeat flag per element for array flag values ([75a569f](https://github.com/hop-top/poly-kit/commit/75a569f7f05feaa90a3a8067a7fef6faf93f995e))

Full diff: [kit/v0.5.0-beta.7...kit/v0.5.0-beta.8](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.7...kit/v0.5.0-beta.8)

## [0.5.0-beta.7](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.6...kit/v0.5.0-beta.7) (2026-11-14)

The hop-top team is happy to announce Kit 0.5.0-beta.7. This release includes new features and bug fixes.


### ⚠ BREAKING CHANGES

* **go/service:** served per-caller budgets and quota counts no longer survive a restart by default. Opt in with service.WithUsageFile(),
* **rs/serve:** serve::command API no longer names clap
* **ts/cli:** unannotated leaf named delete|remove|rm|destroy|purge|drop now needs confirmation on CLI and is blocked on MCP default policy; --dry-run/--confirm/--max-ops/--policy reserved on root
* **cli:** unannotated commands named delete, remove, rm, destroy, purge or drop now require --confirm. Annotate kit/side-effect to opt out.
* **rs/api-server:** the projection no longer accepts confirm or policy from callers; confirm is always no.

### Features

* **authn:** api key get, branded prefix, hash domain, metadata ([72e2110](https://github.com/hop-top/poly-kit/commit/72e21107c0079959d56ff0f78d14357ed433b11e))
* **blob:** local store preserves ContentType via sidecar ([91e006a](https://github.com/hop-top/poly-kit/commit/91e006a21052896ad9038bfcd4036b38277e0ece))
* **blob:** optional Stater for reliable content type ([a6b7e4c](https://github.com/hop-top/poly-kit/commit/a6b7e4c1b2fedc7a6f5819066b68743f91a80a5a))
* **blob:** shared ErrNotFound sentinel across backends ([948d1df](https://github.com/hop-top/poly-kit/commit/948d1dfaa1072516a512e9edfcc4f2b4c5be28cb))
* **cli:** dry-run previews inferred destructive commands ([b53d929](https://github.com/hop-top/poly-kit/commit/b53d9291ab4880e1064704795099c28222f5163c))
* **cli:** gate unannotated destructive-named commands ([7a3d7f4](https://github.com/hop-top/poly-kit/commit/7a3d7f40720c4add04e5d25e1adac9b0c517791f))
* **cmdsurface:** declare secret command output; records withhold it ([a33761b](https://github.com/hop-top/poly-kit/commit/a33761b9ee7eb225cbb9222bed891ef0c4049c7f))
* **cmdsurface:** permission refusal can carry the unauthenticated class ([90a85b2](https://github.com/hop-top/poly-kit/commit/90a85b26b05856fe86f7025cf951245fefc33748))
* **go/service:** serve usage ledger defaults to memory ([e7902eb](https://github.com/hop-top/poly-kit/commit/e7902ebbee140aa586a271f6e4c7f3051fd98135))
* **job:** injectable RunOne cooldown dir, isolate per test ([8cec677](https://github.com/hop-top/poly-kit/commit/8cec67716e60089e65afc7716faa364a045bc3ad))
* **kv:** atomic put-if-absent with ttl ([86d0295](https://github.com/hop-top/poly-kit/commit/86d02957e9ae2e80c53186a73b33cc8ef15d41f3))
* **mcpserve:** configurable stdio caller establishment ([a5a4f25](https://github.com/hop-top/poly-kit/commit/a5a4f25f9880d8a6ae94c5f6a5f9d9e424508454))
* **netpolicy:** host allowlist mode, Go and Rust ([d6d5d56](https://github.com/hop-top/poly-kit/commit/d6d5d564fd9db08eec5e4bbf46e47dd85a7a706f))
* **rs/api-server:** axum REST server in kit middleware stack ([3956dc4](https://github.com/hop-top/poly-kit/commit/3956dc4c6b51b39dea84fc557b4efd00d07c15e0))
* **rs/api-server:** delegation controls ride /v1/commands calls ([391d782](https://github.com/hop-top/poly-kit/commit/391d7825807730c649b2c9dd826008d34918332f))
* **rs/api:** command-tree projection and /v1/commands ([ac4b250](https://github.com/hop-top/poly-kit/commit/ac4b250e925b9a23129cef174d2e440538959ebc))
* **rs/api:** server timeouts, idempotency keys, metrics endpoint ([cb0adc7](https://github.com/hop-top/poly-kit/commit/cb0adc7a02343f7c02c332c44d0464162f3d8439))
* **rs/authn:** bearer tokens + api keys, port of go authn ([b29fd1b](https://github.com/hop-top/poly-kit/commit/b29fd1b2dd81c1850b4c6039f233fd29096fd48a))
* **rs/authn:** remote JWKS and OIDC discovery ([b1fce65](https://github.com/hop-top/poly-kit/commit/b1fce650cda484c68e9b1ed9080af21ca1547521))
* **rs/blob:** persist content type via sidecar, optional Stater ([f3d270f](https://github.com/hop-top/poly-kit/commit/f3d270f4b3684cfbba634112f51b91d5c85b993f))
* **rs/cli:** apply -C/-c, delegation gates, dry-run, validators, alias store ([619fa20](https://github.com/hop-top/poly-kit/commit/619fa20e918687fc78404422284aede8355b1eb2))
* **rs/cli:** autocorrect prompt mode on the controlling terminal ([dfff28a](https://github.com/hop-top/poly-kit/commit/dfff28a443d1eba86846df189aafcc4924dd69c9))
* **rs/cli:** evaluate policy permissions rules ([62fe398](https://github.com/hop-top/poly-kit/commit/62fe398897c3fe271d15956b9556903e81718db6))
* **rs/cli:** kit CLI root, flag-error envelopes, autocorrect, command model ([3a0b70a](https://github.com/hop-top/poly-kit/commit/3a0b70a7e4445ed49f3e66af9e78fd5768e3642b))
* **rs/cli:** kit help renderer, group titles, help topic, themed output ([38e892b](https://github.com/hop-top/poly-kit/commit/38e892b878d56a89ca45834021f8ba8441f1f5a5))
* **rs/cli:** logger honouring -V and --quiet; verbosity accessors ([fd76d5a](https://github.com/hop-top/poly-kit/commit/fd76d5ada52b6e0d0711389eb78cd979d6f6d479))
* **rs/cli:** pluggable served usage store; memory default ([4c87d3a](https://github.com/hop-top/poly-kit/commit/4c87d3a027d839fe377cf721b3613f0e8de3b37e))
* **rs/compliance:** toolspec loader and 12-factor static check; rs leg in run-compliance ([fd8072e](https://github.com/hop-top/poly-kit/commit/fd8072ed62e712cc57d03d6e66a432742cd157fd))
* **rs/domain:** repository port ([b511c0f](https://github.com/hop-top/poly-kit/commit/b511c0f02f66b7a1e0be88bcf00b32318d8565b6))
* **rs/httpcache:** store Vary variants; gate Authorization and private ([8534789](https://github.com/hop-top/poly-kit/commit/8534789ddec068eef0fa71351ffb77fbdedddf8d))
* **rs/identity:** port core/identity ([c951399](https://github.com/hop-top/poly-kit/commit/c9513994ea21b195c02aac605816221e0176ad98))
* **rs/llm:** picker, pool and classifier stage ([b25a07b](https://github.com/hop-top/poly-kit/commit/b25a07bbb3f0e6cbffe7c8dc8a356db7fc5149c1))
* **rs/notify:** port go/runtime/notify ([7c1ec21](https://github.com/hop-top/poly-kit/commit/7c1ec21164a0d309a480a0fb85c4e7b2887a75cc))
* **rs/output:** human formatter ([fa77e41](https://github.com/hop-top/poly-kit/commit/fa77e41e10ec9532be41f9bdd8035b6275e4e3ca))
* **rs/parity:** load contracts/parity/parity.json blocks ([7841b7f](https://github.com/hop-top/poly-kit/commit/7841b7fa6437a3a9765d18ae61a70baeaab3ad89))
* **rs/policy:** port runtime policy engine ([7f6e994](https://github.com/hop-top/poly-kit/commit/7f6e99464c631969fb15ee1d20e18e6fe9c29811))
* **rs/rpc:** Connect, gRPC and gRPC-Web on one port ([d7dd628](https://github.com/hop-top/poly-kit/commit/d7dd628e8cc58e0b477b018130deddd673892f15))
* **rs/serve:** resolve services.&lt;name&gt; keys from config env lookup ([9d3ead8](https://github.com/hop-top/poly-kit/commit/9d3ead83ba10305958d3a0b339da539173e685b4))
* **rs/sideeffect:** port fs/http/bus/exec seams ([13c7e20](https://github.com/hop-top/poly-kit/commit/13c7e208225b3fae4b580b8d3e90c6a79ee70401))
* **rs/socket:** canonical route path; docs for served gates ([efb9dd5](https://github.com/hop-top/poly-kit/commit/efb9dd5a7b906e50ead2cb3c31353c1cae833fd2))
* **rs/socket:** unix-socket JSON-lines transport with peer auth ([a127214](https://github.com/hop-top/poly-kit/commit/a1272146f8fab24dde51107cc6c0478e7aa7f101))
* **rs/sync:** local-first replicator ([d942627](https://github.com/hop-top/poly-kit/commit/d942627e4aaa55e21bedb6e9151ec8863d3442f5))
* **rs/upgrade:** offline-aware release check with cache and notice ([8b1cf8c](https://github.com/hop-top/poly-kit/commit/8b1cf8ce82305e12f76e82b48b365ed34f636614))
* **rs/webhook:** inbound webhook receiver on api-server ([348ab41](https://github.com/hop-top/poly-kit/commit/348ab4133d3cdd4a02200ae3aa27b833c754b5f9))
* **spaced:** rust demo binary ([d3a2bb4](https://github.com/hop-top/poly-kit/commit/d3a2bb43b91be28b9a1c85bd37d6410d3a805a4e))
* **templates:** ship make quality gates in every scaffold ([43c7480](https://github.com/hop-top/poly-kit/commit/43c7480128b3e75c0d8b2a6ae0226b39b86e6d55))
* **ts/cli:** delegation gate, side-effect inference ([692582a](https://github.com/hop-top/poly-kit/commit/692582ad6bd12757b5fa9199266a5e0584c108eb))
* **upgrade:** WithTagPrefix and WithIncludePrereleases ([d13c379](https://github.com/hop-top/poly-kit/commit/d13c379b35a572addd07561ff4c9674f65767611))
* **webhook:** inbound receiver on api router, Go ([00ddfd1](https://github.com/hop-top/poly-kit/commit/00ddfd1ff61abc135558244663ba4dcc28306617))


### Bug Fixes

* **api:** bound websocket subscription patterns ([e7ca21c](https://github.com/hop-top/poly-kit/commit/e7ca21ce212e42a4fb77409ecb37f3bf6b993510))
* **api:** guard websocket subscriptions against concurrent access ([ab83723](https://github.com/hop-top/poly-kit/commit/ab837230f6fc2c32fe101fce30bdff9c4458c488))
* **api:** validate inbound X-Request-ID, mint fresh otherwise ([a6dfdf5](https://github.com/hop-top/poly-kit/commit/a6dfdf5caaddfff7cc45f7909db4ae97f57d8731))
* **authn:** api key last-use stamp cannot undo a revoke ([b19bca6](https://github.com/hop-top/poly-kit/commit/b19bca6191e8324b41943cfaf8e2c4a1f39ddbe0))
* **blob:** idempotent local Delete, shared provider conformance suite ([95154b5](https://github.com/hop-top/poly-kit/commit/95154b5ea5485af28b2a4341e13e2b70cc5b3416))
* **blob:** reserve metadata dir case- and trailing-dot-insensitively ([b660dee](https://github.com/hop-top/poly-kit/commit/b660deef119b787e4a4cbbc5c9c57c0609c8eb88))
* **bridge:** enforce one-kind rule in Payload marshal ([ce0e0ac](https://github.com/hop-top/poly-kit/commit/ce0e0ac5370d871850f4a6be5e68a985a443116b))
* **cli:** drop fang's man command before re-executing a root ([14fc196](https://github.com/hop-top/poly-kit/commit/14fc19654560ef544d9c442af9f6191969ddfde8))
* **cli:** uri leaf --policy file no longer read as delegation policy name ([929ce93](https://github.com/hop-top/poly-kit/commit/929ce93b24f7010a9592a78e01d8b7687015c9e5))
* **cmdsurface:** REST accepts inherited persistent flags ([640db11](https://github.com/hop-top/poly-kit/commit/640db1135cefe257729b7ea2aff0e8bdb6cb50c5))
* **contracts:** blob-v1 delete of missing key succeeds ([3f7c8b5](https://github.com/hop-top/poly-kit/commit/3f7c8b5a3fe41f3bed2971665d96d0de88cbeb55))
* **cross-lang:** rs runner keeps the real RUSTUP_HOME ([b4a73a0](https://github.com/hop-top/poly-kit/commit/b4a73a06715474d47a9f7830ec64bc839c3cc3f9))
* **deps:** go 1.27.4 toolchain for GO-2026-6859 ([3787e94](https://github.com/hop-top/poly-kit/commit/3787e94a86de0f9e8e337237ab66626e7072d7ce))
* **deps:** hono 4.13.16 in sdk/ts ([7c20fb7](https://github.com/hop-top/poly-kit/commit/7c20fb7b5d9dda0ff949b05bac2460cf33991fe9))
* **deps:** override minimatch to 11.0.3 ([5a80408](https://github.com/hop-top/poly-kit/commit/5a80408a5efa8b59775672d72d107dc8bb25baba))
* **httpcache:** honor Vary, gate Authorization responses per RFC 9111 ([e0de00f](https://github.com/hop-top/poly-kit/commit/e0de00fc4c75aaf246063d3b06f0f4e6b14c4c10))
* **httpcache:** never store Cache-Control: private responses ([b99b1ff](https://github.com/hop-top/poly-kit/commit/b99b1ff19b3929ef28c7f663bca405466ab85204))
* **httpcache:** store authenticated responses only when public ([f93b580](https://github.com/hop-top/poly-kit/commit/f93b58066194bc9f05e1dd98690c514f6e6424c1))
* **init:** derive cli-php vendor and namespaces without an org ([2904edd](https://github.com/hop-top/poly-kit/commit/2904edd0e65e6b97a1ba8155447a38cfd15481ad))
* **job:** publish job.* events, honor ClaimTTL in mock, harden poller ([0be03f8](https://github.com/hop-top/poly-kit/commit/0be03f8282b47bb30fea0bfc20a2649b3144635b))
* **markdown:** auto-detect color support in Render/RenderWith ([acf3d5f](https://github.com/hop-top/poly-kit/commit/acf3d5f117f2029f6fb5f69a5cc9d4fab1282514))
* **netpolicy:** judge every redirect hop in rs guarded client ([54c5fe8](https://github.com/hop-top/poly-kit/commit/54c5fe81fc3060ea265c38d3d9d3f094b073d1a4))
* **netpolicy:** refuse cross-origin redirect hops carrying non-allowlisted headers ([1289538](https://github.com/hop-top/poly-kit/commit/1289538c48201359780533e706fa875b5c9c0506))
* **netpolicy:** route guarded http clients through NewClient ([2317273](https://github.com/hop-top/poly-kit/commit/2317273bd5f5e2607260556acbf15fa1601fa3b0))
* **parity:** re-exec children reuse the rs build ([ccbcb4d](https://github.com/hop-top/poly-kit/commit/ccbcb4de4eb1bf62e3ca83630b442e1b5a9eef51))
* **php:** register scaffold commands with addCommand ([03ed043](https://github.com/hop-top/poly-kit/commit/03ed043b551e63aaf1c8cd460feece12372720c6))
* **projects:** refuse Write/Delete on malformed or newer-schema registry ([183314a](https://github.com/hop-top/poly-kit/commit/183314a0aff688fc46e2814c07e53076a2100057))
* **py/cli:** leaf-local confirm and max-ops follow Go ([c6674fb](https://github.com/hop-top/poly-kit/commit/c6674fb6f50309be55575de15ffa263e07727f7a))
* **release:** leave the manifest to release PRs across the rs move ([64ea248](https://github.com/hop-top/poly-kit/commit/64ea2481e138d933b5f75580d98cc421728903b2))
* **rs blob:** list order per directory by name, match Go walk (a/b before a.txt) ([0c10d7e](https://github.com/hop-top/poly-kit/commit/0c10d7e49166dee729a21d7a0d4f58ff62a59840))
* **rs/api-server:** caller confirm and confirm-token follow Go's projection model ([67ffe16](https://github.com/hop-top/poly-kit/commit/67ffe16f8d5ba881f69d72984c183c1d517fa033))
* **rs/api-server:** callers cannot name a policy or approve themselves ([9e9fe3c](https://github.com/hop-top/poly-kit/commit/9e9fe3c45c2492739f10edb91c2349eb37eabbee))
* **rs/api-server:** callers cannot self-approve via confirm-token or leaf-local controls ([aa8709e](https://github.com/hop-top/poly-kit/commit/aa8709e143b22f65c472ddb89bb5292630a2ef9f))
* **rs:** repoint paths for modules added before the move ([b833856](https://github.com/hop-top/poly-kit/commit/b8338560ef793c40c490c39c6dc64a1f9711e54b))
* **scripts:** full-on-delete survives a mass deletion ([3065abe](https://github.com/hop-top/poly-kit/commit/3065abe177c849377090ba8bfff7af0e07fee34d))
* **serve:** treat ready-then-return as ready, not start failure ([ec81e24](https://github.com/hop-top/poly-kit/commit/ec81e24a02e5300bc0dda19cfc8cc827bae72a5f))
* **templates:** cli-go make setup writes go.sum on a fresh scaffold ([dc6ddcd](https://github.com/hop-top/poly-kit/commit/dc6ddcd9cefb3979739dbcdb54a5873aedf0f2cf))
* **templates:** honor --org over vanity module prefix; fix 12fc badge link ([a6d7bc5](https://github.com/hop-top/poly-kit/commit/a6d7bc52237054eb4ce6e15fb17b0f81197484ae))
* **toolspec:** dry_run_supported counts inferred destructive leaves ([8cb1f6c](https://github.com/hop-top/poly-kit/commit/8cb1f6c60bca7033fd9a137113eb3851bc94b2bb))
* **ts/cli:** refuse malformed side-effect tiers before running ([582dc3a](https://github.com/hop-top/poly-kit/commit/582dc3a86e292a1d9ff6ce1bc2576a4559545c80))
* **ts:** ship a self-contained TypeID, drop the typeid-js runtime dep ([c5aa133](https://github.com/hop-top/poly-kit/commit/c5aa133e826330d47b29e2b46e51c9e07ad4fa7a))
* **util:** assert calendar-day semantics for tomorrow across DST ([2dcebf2](https://github.com/hop-top/poly-kit/commit/2dcebf2f2e09b3f3d6bcb96a42996c7d738c565d))
* **webhook:** bind claims to content; validate timestamp and name ([3d24c26](https://github.com/hop-top/poly-kit/commit/3d24c2676de24dc5023e6e0dd2c2bf06b25bae32))
* xdg gated on cli (serve-cli alone failed to build) ([7ac327b](https://github.com/hop-top/poly-kit/commit/7ac327bd3fec739ec05ee87adc16dbfbb52ad9f5))


### Refactored

* **rs/serve:** serve command on CommandSpec, not clap ([7ac327b](https://github.com/hop-top/poly-kit/commit/7ac327bd3fec739ec05ee87adc16dbfbb52ad9f5))

Full diff: [kit/v0.5.0-beta.6...kit/v0.5.0-beta.7](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.6...kit/v0.5.0-beta.7)

## [0.5.0-beta.6](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.5...kit/v0.5.0-beta.6) (2026-10-30)

The hop-top team is happy to announce Kit 0.5.0-beta.6. This release includes new features and bug fixes.


### Features

* **cmdreflect:** flag choices, variadic args ([464b8cc](https://github.com/hop-top/poly-kit/commit/464b8ccd8c98ad083134b5537a2ae48f34881ef9))
* **toolspec:** flag default/choices, arg variadic, idempotent class ([a5820a9](https://github.com/hop-top/poly-kit/commit/a5820a92cfa5833fd01fdd50d7f8f98eb3d153cc))
* **toolspec:** manifest 1.2 — required, choices, variadic ([ccb522b](https://github.com/hop-top/poly-kit/commit/ccb522bf195987fc3b6bde03661b9ff120641f1c))


### Bug Fixes

* **toolspec:** project retryable; lossless manifest adapter ([d418400](https://github.com/hop-top/poly-kit/commit/d4184006ef23f15670504f9e3d2183e9bb520af3))

Full diff: [kit/v0.5.0-beta.5...kit/v0.5.0-beta.6](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.5...kit/v0.5.0-beta.6)

## [0.5.0-beta.5](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.4...kit/v0.5.0-beta.5) (2026-10-30)

The hop-top team is happy to announce Kit 0.5.0-beta.5. This release includes new features and bug fixes.


### Features

* **mcpsdk:** WithToolNameSeparator mount option ([26b75ea](https://github.com/hop-top/poly-kit/commit/26b75eacc6247786775a3468afd4b98def39216c))
* **mcp:** tool_name_separator mount option in py sdk ([fd51fda](https://github.com/hop-top/poly-kit/commit/fd51fdacd1c150d95752d310f61a92d50fb6bed7))
* **mcp:** tool_name_separator mount option in rs sdk ([8da95a4](https://github.com/hop-top/poly-kit/commit/8da95a4af8650bac80b0d949d47122b3e658bc1f))
* **mcp:** toolNameSeparator mount option in php sdk ([04b9577](https://github.com/hop-top/poly-kit/commit/04b957797a953e2c8a4242e1701adf9f99ba61cd))
* **mcp:** toolNameSeparator mount option in ts sdk ([0d0111c](https://github.com/hop-top/poly-kit/commit/0d0111c4600f7ac6be7fe013f96f757230f90467))
* **php/mcp:** audit mount hook for refusals ([220df04](https://github.com/hop-top/poly-kit/commit/220df04bf79a18da6292cedd8df939ab1fdaab3b))
* **php/mcp:** stdio transport ([97852f1](https://github.com/hop-top/poly-kit/commit/97852f1e14ceb442cc46bc7863769717b95f8854))
* **py/mcp:** audit mount hook for refusals ([d778df5](https://github.com/hop-top/poly-kit/commit/d778df54950e5653c8de27cde6348e3122a6248c))
* **py/mcp:** positional args via args array ([1137e3a](https://github.com/hop-top/poly-kit/commit/1137e3a5119978f43822dd5d4f5de8d32f041d58))
* **py/mcp:** serve_stdio transport ([dcb8aaa](https://github.com/hop-top/poly-kit/commit/dcb8aaa389bb1027d87acdf41db1ec1c13155f0a))
* **rs/mcp:** audit mount hook for refusals ([90218f0](https://github.com/hop-top/poly-kit/commit/90218f0d60853539858b9280e3834d50cc273ce1))
* **rs/mcp:** stdio transport ([461aded](https://github.com/hop-top/poly-kit/commit/461aded88e3bfbdfeba574e8420b5171a361714c))
* **ts/mcp:** audit mount hook for refusals ([1f63a5f](https://github.com/hop-top/poly-kit/commit/1f63a5f89cd7ba8c25345ed9478a4a753f5bef28))
* **ts/mcp:** serveStdio transport ([7ab69a6](https://github.com/hop-top/poly-kit/commit/7ab69a622cc1f3c07b7fb6e51234235a5a992b2f))
* **ts/toolspec:** skip builtins, includeHidden in toolSpecFromCommand ([2962a7c](https://github.com/hop-top/poly-kit/commit/2962a7cfac4244d5c3bcdc40bceba24dac92f694))


### Bug Fixes

* **mcp:** no reply to notifications; ping returns {} ([f24c097](https://github.com/hop-top/poly-kit/commit/f24c09796642894a2329a6170a160283a15c38af))
* **py/alias:** default bridge proxies multi-word targets ([886d71a](https://github.com/hop-top/poly-kit/commit/886d71a35e43cbf925894f34b5720277b2016efb))
* **py/alias:** offer default alias proxies in completion ([4ee0678](https://github.com/hop-top/poly-kit/commit/4ee06783f44502753aaab95d7aa5498d520502ff))
* **py/config:** deep-merge layers like other ports ([a7d1700](https://github.com/hop-top/poly-kit/commit/a7d1700d0c430dea01521850db6b970ecc8cab03))
* **py/toolspec:** loader types match go/ts spec ([2af0824](https://github.com/hop-top/poly-kit/commit/2af082460f116b14ab58f5fa3ab3dec67e3133ea))
* **toolspec:** skip non-runnable builtins and hidden groups ([68e95f7](https://github.com/hop-top/poly-kit/commit/68e95f7b71bc1f5cb211bf35cc766cd874d25f65))
* **ts/mcp:** negated, repeatable option types and default/enum in bridge schema ([863a448](https://github.com/hop-top/poly-kit/commit/863a448e899fc8e6d66f675604fc9427ce6d9b80))
* **ts/mcp:** publish positional args as the Go "args" array ([c47db88](https://github.com/hop-top/poly-kit/commit/c47db88b6f3e7e2594ee103cd87375d19f518e13))
* **ts/toolspec:** negatable flags typed bool ([79cfeb4](https://github.com/hop-top/poly-kit/commit/79cfeb4cc0b31d449b2b23487949dffce518f63d))

Full diff: [kit/v0.5.0-beta.4...kit/v0.5.0-beta.5](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.4...kit/v0.5.0-beta.5)

## [0.5.0-beta.4](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.3...kit/v0.5.0-beta.4) (2026-10-29)

The hop-top team is happy to announce Kit 0.5.0-beta.4. This release includes new features and bug fixes.


### Features

* **go/alias:** bridge options, ValidateName, DetectCycles ([083fef7](https://github.com/hop-top/poly-kit/commit/083fef7a1ee4005c79b1515207ecb8916d503444))


### Bug Fixes

* **go/alias:** leave real-command proxies out of alias completion ([d962d32](https://github.com/hop-top/poly-kit/commit/d962d32b4efd5ec6d73e8ecd8f3ec476e836ae6a))

Full diff: [kit/v0.5.0-beta.3...kit/v0.5.0-beta.4](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.3...kit/v0.5.0-beta.4)

## [0.5.0-beta.3](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.2...kit/v0.5.0-beta.3) (2026-10-29)

The hop-top team is happy to announce Kit 0.5.0-beta.3. This release includes new features and bug fixes.


### ⚠ BREAKING CHANGES

* **ts/completion:** generateBashCompletion/Zsh/Fish now return cobra's dynamic scripts, which call `<prog> __complete` (static word lists, `_<prog>_completions` and `-d` descriptions are gone); scripts from the old version must be regenerated. completion leaves take --no-descriptions and include powershell; leaf descriptions follow cobra. The undocumented `(cmd as any).__completionRegistry` hook was never read; use bindFlag/bindArgs (CompletionRegistry stays a plain lookup table, as in Go and Rust).

### Features

* **go/toolspec:** carry exit codes on Command ([7b304a4](https://github.com/hop-top/poly-kit/commit/7b304a4edd0611e21be0a514c4cee404e1b82c99))
* **ts/completion:** cobra scripts and __complete engine ([be7ca8c](https://github.com/hop-top/poly-kit/commit/be7ca8c4063fe6f21706b4c1cdf8d5a52a793724))
* **ts/config:** export mergeLayers, merge policies, load parsers ([1db83db](https://github.com/hop-top/poly-kit/commit/1db83dbd7ec6dd3e704728b63b609881e960b469))
* **ts/config:** wildcard segments in arrayPolicyByPath ([bfa69c3](https://github.com/hop-top/poly-kit/commit/bfa69c37ba3d79fa81bc149137dab96fc5ed4d94))
* **ts/log:** injectable output sink for logger ([f0bf7b0](https://github.com/hop-top/poly-kit/commit/f0bf7b00550217269c66afbd7c37c953e959fe91))
* **ts/toolspec:** build ToolSpec from commander tree ([027a37c](https://github.com/hop-top/poly-kit/commit/027a37c12d478061785d7d26a32537f6cebebd9d))
* **ts/toolspec:** carry exit codes on Command ([27f3213](https://github.com/hop-top/poly-kit/commit/27f321372e38df26114107f7f7823284cb107551))
* **ts/toolspec:** port Go manifest builder with byte parity ([db30af7](https://github.com/hop-top/poly-kit/commit/db30af72d64addbb934b378bae23271e6b0abdd7))
* **ts/toolspec:** port spec and spec coverage commands ([979abcd](https://github.com/hop-top/poly-kit/commit/979abcd85c872c9dca15d2c275eee149f2dfdb4e))


### Bug Fixes

* **ts/toolspec:** forward spec --version past the program version flag ([afbf3a8](https://github.com/hop-top/poly-kit/commit/afbf3a89001d432dbbbf6a971051a5c6ea625e2f))

Full diff: [kit/v0.5.0-beta.2...kit/v0.5.0-beta.3](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.2...kit/v0.5.0-beta.3)

## [0.5.0-beta.2](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.1...kit/v0.5.0-beta.2) (2026-10-29)

The hop-top team is happy to announce Kit 0.5.0-beta.2. This release includes new features and bug fixes.


### ⚠ BREAKING CHANGES

* **go/llm:** openai schemes and routellm no longer follow redirects; a 3xx fails as *llmerrors.HTTPStatusError with its status, not fallbackable. Error messages carry REDACTED where a response echoed the key.
* **ts:** TS routellm URI base_url / provider base URL now beats ROUTELLM_BASE_URL and extras routellm.base_url.
* **llm:** openai stream caps, truncation error, StreamWithTools
* **py:** provider base_url on routellm now names a RouteLLM server (http mode) instead of the in-process Controller api_base; set extras api_base for the Controller upstream. parse_router_threshold classifies via parse_model_field: non-numeric suffix -> tier error.
* **ts:** URI api_key outranks LLM_API_KEY; URI base_url/host outrank LLM_BASE_URL; params no longer percent-decoded; empty model parses; parse error texts changed; LLM_API_KEY not lent to routellm, lmstudio or unregistered schemes; llm.yaml now read; an env key no longer reaches a URI-named endpoint trusted only via ANTHROPIC_BASE_URL.
* **llm:** request and response bus events carry no content
* **llm:** anthropic joins every system message
* **llm:** split 403 into permission-denied error
* **py:** Anthropic and OpenAI llm adapters with tool calling
* **py:** Anthropic and OpenAI llm adapters with tool calling ([#583](https://github.com/hop-top/poly-kit/issues/583))
* **cmdsurface:** cap buffered runner output per stream
* **cmdsurface:** cap buffered runner output per stream ([#575](https://github.com/hop-top/poly-kit/issues/575))
* **cmdsurface:** Run results, and the done Result of Stream, keep at most 16MiB of stdout and of stderr by default, ending with a truncation marker and Truncated set. Raise with WithOutputCap.
* **llm:** key to a plain-http non-loopback base URL or to a host named only by the URI is refused; userinfo base URLs refused; anthropic token and workspace header withheld from untrusted base URLs.
* **llm:** a resolved key is refused (ErrKeyEndpoint) for a configured plain-http base URL on a non-loopback host, and for a host named only by the URI (base_url or host form) unless it shares an origin with the provider default, llm.yaml base_url or LLM_BASE_URL. Configure the host in llm.yaml or LLM_BASE_URL, use https, or pass api_key in the URI. Base URLs with userinfo are refused.
* **deps:** `impl From<mti::MagicTypeIdError> for IdError` removed; mti no longer a dependency. Map mti errors yourself if converting them.
* **examples:** `relay listen` without --trust no longer accepts unauthenticated peers; pass --allow-anonymous for the old behaviour.
* **cli:** a tool with cli.WithIdentity and no serve option now has a kit-reserved `token` command (create, decode, claims). An adopter command named `token` mounted after cli.New collides; mount it through an option to cli.New to have the kit leaves grafted into it.

### Features

* **breaker:** kit-side circuit state machine with clock seam ([f963fe2](https://github.com/hop-top/poly-kit/commit/f963fe29263a2cd8127b91cbc8065ea63a88a2f7))
* **bus:** acknowledged network publish ([31b1931](https://github.com/hop-top/poly-kit/commit/31b193110217b44c715e4ed7a51da76e4cf5f166))
* **bus:** acknowledged network publish ([#564](https://github.com/hop-top/poly-kit/issues/564)) ([31b1931](https://github.com/hop-top/poly-kit/commit/31b193110217b44c715e4ed7a51da76e4cf5f166))
* **bus:** acknowledged publish from dialer to acceptor ([168bc8a](https://github.com/hop-top/poly-kit/commit/168bc8aefcb36cda31ac1d621cc748c841bbc710))
* **bus:** cloudevents 1.0 shaping for kit events ([2ed3acf](https://github.com/hop-top/poly-kit/commit/2ed3acfd14fbf390ee770b00e3ec213e6315b89c))
* **bus:** ordered publish observer hook ([0ee4677](https://github.com/hop-top/poly-kit/commit/0ee4677c1298bbba09abb57aaea8eea156aad654))
* **bus:** stream links in the network adapter ([f75c338](https://github.com/hop-top/poly-kit/commit/f75c338e98aef61587b501da564e2b75aa2d167e))
* **bus:** stream protocol core and conformance vectors ([3bd24a1](https://github.com/hop-top/poly-kit/commit/3bd24a1c8ce7bf336b481da63b3d6619a3ca57fb))
* **cli:** completion fig and completion usage spec exports ([dcbb3a0](https://github.com/hop-top/poly-kit/commit/dcbb3a071e063015d2aaf76bfd4b1cca9a4190d4))
* **cli:** mount token create/decode/claims on bare identity ([bba4757](https://github.com/hop-top/poly-kit/commit/bba475700bef47ac97f04442b0e45039199da9d3))
* **cli:** peers count as serve option for token ([2970632](https://github.com/hop-top/poly-kit/commit/297063221bee0645e3e7e9f428e522361fa254ac))
* **cmdsurface:** cap buffered runner output per stream ([bdc1426](https://github.com/hop-top/poly-kit/commit/bdc1426acfc3e8e2cb4f4f753e09b344a44c3261))
* **cmdsurface:** cap buffered runner output per stream ([897e75a](https://github.com/hop-top/poly-kit/commit/897e75adace343b72c9bb77876c053873ae0e151))
* **cmdsurface:** cap buffered runner output per stream ([#575](https://github.com/hop-top/poly-kit/issues/575)) ([bdc1426](https://github.com/hop-top/poly-kit/commit/bdc1426acfc3e8e2cb4f4f753e09b344a44c3261))
* **consent:** per-capability grants with audit and revoke ([aee13cb](https://github.com/hop-top/poly-kit/commit/aee13cb53de96badb68de14a679ca431f5cebbf2))
* **consent:** per-tool grants file, refused events, confirmed delivery ([4caa77a](https://github.com/hop-top/poly-kit/commit/4caa77a1574630cff50cc051ed4db6d2cbcc88c9))
* **examples:** relay authenticates with self-signed tokens ([d48985c](https://github.com/hop-top/poly-kit/commit/d48985cee05b58be51df0eeeeb03ca62fc35a907))
* **examples:** relay listen requires --trust or --allow-anonymous ([e415fdb](https://github.com/hop-top/poly-kit/commit/e415fdb316d94e9f1d6ef19118595eade31d8dd6))
* **llm:** anthropic joins every system message ([42dc6d1](https://github.com/hop-top/poly-kit/commit/42dc6d187ac0d50b1d9fa91510257f7607b1b11e))
* **llm:** extended thinking and prompt caching ([5e31569](https://github.com/hop-top/poly-kit/commit/5e31569a70ab865977fbaef5b99f0c10666e8e81))
* **llm:** gemini StreamWithTools with tool-call and usage stream events ([d9dacad](https://github.com/hop-top/poly-kit/commit/d9dacad263b20945a27fedbf66605b6b6d10e319))
* **llm:** hermetic resolve option; document sync secret store ([25be0dc](https://github.com/hop-top/poly-kit/commit/25be0dca999152360d8c93c191ea7c66fa9dbe30))
* **llm:** openai stream caps, truncation error, StreamWithTools ([a72eaf2](https://github.com/hop-top/poly-kit/commit/a72eaf2493d4404b45e623401385894d4896f367))
* **llm:** request and response bus events carry no content ([0a5bef9](https://github.com/hop-top/poly-kit/commit/0a5bef95b7e27992aeafee63fa972b28c2217f42))
* **llm:** Request.ToolChoice across adapters ([ad40094](https://github.com/hop-top/poly-kit/commit/ad400941b866ae9055389ed7048b1aff453a887b))
* **llm:** routellm StreamWithTools and size-cap params ([2400aad](https://github.com/hop-top/poly-kit/commit/2400aad21cbbe6768fdb482d53aa79dcb092d2a3))
* **llm:** split 403 into permission-denied error ([76bc153](https://github.com/hop-top/poly-kit/commit/76bc153836277e6f14f94bbdcbf0b557d3b92a50))
* **llm:** stream tool-call and usage events on opt-in ([5a0824e](https://github.com/hop-top/poly-kit/commit/5a0824e33c9763746ddd8eb683c738c92111b32e))
* **llm:** stream with tools ([f03c9bd](https://github.com/hop-top/poly-kit/commit/f03c9bd59a4794c7170281f90b2d03e3bb147439))
* **llm:** validate and reversibly sanitize tool names in adapters ([f8314ff](https://github.com/hop-top/poly-kit/commit/f8314ffd76627080f9e246fc2fb12e4116e3d21e))
* **llm:** validate and reversibly sanitize tool names in adapters ([9fd7b53](https://github.com/hop-top/poly-kit/commit/9fd7b53fb1155f3f7042dc5c973e1e47d4b56fb4))
* **llm:** validate and reversibly sanitize tool names in adapters ([#577](https://github.com/hop-top/poly-kit/issues/577)) ([f8314ff](https://github.com/hop-top/poly-kit/commit/f8314ffd76627080f9e246fc2fb12e4116e3d21e))
* **py:** Anthropic and OpenAI llm adapters with tool calling ([0c81c43](https://github.com/hop-top/poly-kit/commit/0c81c431208b51160880302481cf269f6d10cd50))
* **py:** Anthropic and OpenAI llm adapters with tool calling ([#583](https://github.com/hop-top/poly-kit/issues/583)) ([0c81c43](https://github.com/hop-top/poly-kit/commit/0c81c431208b51160880302481cf269f6d10cd50))
* **py:** llm anthropic and openai adapters with tool calling ([ddc3ee3](https://github.com/hop-top/poly-kit/commit/ddc3ee342a1b6313b2f2cf01129cd680263a5d03))
* **py:** llm permission-denied error and anthropic system joining ([2781ea0](https://github.com/hop-top/poly-kit/commit/2781ea0037f633f65dcf84633c776f7790a4d2ae))
* **py:** routellm http mode with tier names ([dc32422](https://github.com/hop-top/poly-kit/commit/dc32422869cf0c55407a449820c270baed316a2d))
* **py:** tool-name validation and reversible sanitizing ([d7563b0](https://github.com/hop-top/poly-kit/commit/d7563b0ac3d6189e8c755c959c47071a1483fdf9))
* **py:** tool-name validation and reversible sanitizing ([#580](https://github.com/hop-top/poly-kit/issues/580)) ([d7563b0](https://github.com/hop-top/poly-kit/commit/d7563b0ac3d6189e8c755c959c47071a1483fdf9))
* **py:** validate and reversibly sanitize llm tool names ([31c4eef](https://github.com/hop-top/poly-kit/commit/31c4eef0e01c502e47b3fe89d14fafcf1a5abe30))
* **redact:** distinctive rules skip keyword gate and entropy in Apply ([f68ccb1](https://github.com/hop-top/poly-kit/commit/f68ccb1101e7e358232fdada47a135a14b2c8762))
* **redact:** single-pass spans and gitleaks rule semantics ([7f17a86](https://github.com/hop-top/poly-kit/commit/7f17a86105ab3bfaf5c282e42f5784c3f1c21eff))
* **rs:** acknowledged publish, dialer side ([f1fc50b](https://github.com/hop-top/poly-kit/commit/f1fc50b6a163dee99a3955275b34cf6e4356d008))
* **rs:** async subscribe with bounded pool and draining close ([6a54a9a](https://github.com/hop-top/poly-kit/commit/6a54a9aeaffd4e081e848a2ed2d4a1a0f7aea2c6))
* **rs:** bus enforcement mode from string, env and config ([894c4b2](https://github.com/hop-top/poly-kit/commit/894c4b2c0218f51da1d23ad77a93dd302f84768b))
* **rs:** bus sinks, TeeBus and the KIT_BUS_SINK env switch ([daf4142](https://github.com/hop-top/poly-kit/commit/daf4142e22fc66dd877585256fec0acba61d335a))
* **rs:** circuit breaker ([519f9d9](https://github.com/hop-top/poly-kit/commit/519f9d943c505d1650f240f31341c8994933136a))
* **rs:** completion fig and completion usage spec exports ([8a4dba5](https://github.com/hop-top/poly-kit/commit/8a4dba574e99c57f799ba201a785a4fa6ab21c4a))
* **rs:** domain state machine, port of the Go runtime/domain one ([dac4065](https://github.com/hop-top/poly-kit/commit/dac406537447321c875269b785026b3f52e0a299))
* **rs:** event envelope parity ([2b14f2e](https://github.com/hop-top/poly-kit/commit/2b14f2ea30e032c2a147d3ce4fad90b543450623))
* **rs:** extended thinking and prompt caching ([b10e15c](https://github.com/hop-top/poly-kit/commit/b10e15c85a4e4999710885a4b26551f481948705))
* **rs:** JSON document migrator ([df575be](https://github.com/hop-top/poly-kit/commit/df575be396e28b498a0917f921454e2f987b2e15))
* **rs:** llm core and Anthropic adapter ([7930bf3](https://github.com/hop-top/poly-kit/commit/7930bf3d78cee593c41bfef5d4bee8568f188b67))
* **rs:** per-capability consent grants ([41872ea](https://github.com/hop-top/poly-kit/commit/41872ead16ff45a3367ca942f9cb6ccef83abdef))
* **rs:** redact with gitleaks rule semantics ([a48293a](https://github.com/hop-top/poly-kit/commit/a48293a1687c01e83ee585571c9ff63dd09359ba))
* **rs:** retry and backoff policy ([a5559ec](https://github.com/hop-top/poly-kit/commit/a5559ec68851664bf4c6d6f596c7ed0d77fa8760))
* **rs:** topic builder and parse ([5ea741a](https://github.com/hop-top/poly-kit/commit/5ea741aaf580f69a2a3a9eb0c2a8b4acf937bd06))
* **rs:** upgrade parity with Go ([facae7d](https://github.com/hop-top/poly-kit/commit/facae7d8005926ec54fcb63f2d56226bffc820e3))
* **rs:** versioned state migrations ([71c4417](https://github.com/hop-top/poly-kit/commit/71c44173856d85c341b2479e9a31662134fae52a))
* **serve:** prepare phase before any service starts ([285cc1e](https://github.com/hop-top/poly-kit/commit/285cc1e400189c75842e00590a88437023eee078))
* **transportsvc:** reflect and prepare transport in prepare phase ([147c724](https://github.com/hop-top/poly-kit/commit/147c724da450d5dd9ca6ac46f746dd16576b1391))
* **ts:** accept routellm tier names in model field ([aecd6bb](https://github.com/hop-top/poly-kit/commit/aecd6bb5bffbc49566d46b3f4d0ad87b0f518cf6))
* **ts:** llm parseURI, llm.yaml and key resolution as in Go ([50d2f39](https://github.com/hop-top/poly-kit/commit/50d2f3934db7ad18086d4bc19dffe688d1e63b53))
* **ts:** tool-name validation and reversible sanitizing ([e484b1c](https://github.com/hop-top/poly-kit/commit/e484b1cd23b80dff7fe9898b59765161995fd16f))
* **ts:** tool-name validation and reversible sanitizing ([#579](https://github.com/hop-top/poly-kit/issues/579)) ([e484b1c](https://github.com/hop-top/poly-kit/commit/e484b1cd23b80dff7fe9898b59765161995fd16f))
* **ts:** validate and reversibly sanitize llm tool names ([bc18b50](https://github.com/hop-top/poly-kit/commit/bc18b5057f68b2250e1758951adb83011aae9b2d))
* **upgrade:** pure JSON document migrator ([49a0874](https://github.com/hop-top/poly-kit/commit/49a087488ffe26915d6a1141c0cb6abfdf3aae5d))
* **upgrade:** verify-after, lifecycle events, per-migrator registry and data dir ([703cda1](https://github.com/hop-top/poly-kit/commit/703cda1245fb2bddc0c7ad992493aafdaca21d27))


### Bug Fixes

* **breaker:** Allow and wrap helpers no longer count no-ops as successes ([6eca7b3](https://github.com/hop-top/poly-kit/commit/6eca7b39831f13c72a8641bbd1c0d1697fe80631))
* **breaker:** OnTrip honours Warn and Degrade ([6615d06](https://github.com/hop-top/poly-kit/commit/6615d06a3ebc9ebe135bfb2b914c109523f76527))
* **breaker:** Reset clears the failure window in every state ([fa14b8b](https://github.com/hop-top/poly-kit/commit/fa14b8b86c8e5a6fdc4fe3a0670b10da72ba7f0d))
* **breaker:** Trip logs cooldown expiry before counting the trip ([b028ae4](https://github.com/hop-top/poly-kit/commit/b028ae4bf54daf175bad4c07d65082c1479d67b0))
* **breaker:** trips_total counts automatic opens ([6dfd500](https://github.com/hop-top/poly-kit/commit/6dfd5003f21d729581ffa537ba5555f3c7ad14af))
* **bus:** back off redials of links that drop right after coming up ([c922865](https://github.com/hop-top/poly-kit/commit/c9228655daaf81cf902d2031d7a8e6a6d71fa5cd))
* **bus:** bound puback dedupe per peer, never ack an unknown result ([84fbae7](https://github.com/hop-top/poly-kit/commit/84fbae7203a12380d549d5fe17acdadafd42bb26))
* **bus:** exact cloudevents frame detection and ids on kit frames ([9b9bd39](https://github.com/hop-top/poly-kit/commit/9b9bd39e16ec1832fbe167cb4e69cbe414400236))
* **bus:** exact kit-frame keys, null frames, contract precision ([66f9f44](https://github.com/hop-top/poly-kit/commit/66f9f4414589ed086f8c5ccbea0c93984a798ac7))
* **bus:** key puback dedupe on verified principal, never a raw token ([32bbe90](https://github.com/hop-top/poly-kit/commit/32bbe9028f23c0471b794effd065376789f34257))
* **bus:** never lose a redial to a reconnect loop on its way out ([a94972b](https://github.com/hop-top/poly-kit/commit/a94972be793f11d4f8f2a2f139d721aa6ea9cee3))
* **bus:** one redial state machine for every reconnect entry point ([73dbcbf](https://github.com/hop-top/poly-kit/commit/73dbcbf2a2964a03c303c629e4925bf0d16dc1b9))
* **bus:** reentrancy for async handlers, peer offset checks, outbox write failures ([606c211](https://github.com/hop-top/poly-kit/commit/606c211ada6072e7882e076f1a3b5632325f4a08))
* **bus:** reflect.Pointer over deprecated reflect.Ptr ([e42d4ac](https://github.com/hop-top/poly-kit/commit/e42d4ac3af643595cc23d5cbd01df3a0e8fe7f1d))
* **bus:** reject event timestamps with unencodable offsets ([7a191af](https://github.com/hop-top/poly-kit/commit/7a191af15093ed53c95dc819264baa3a546f7026))
* **bus:** relay loops, echoes and orphaned inbound links ([fb148dc](https://github.com/hop-top/poly-kit/commit/fb148dcdf6c050392f15e1da9a2834bcf50a884c))
* **bus:** scope puback dedupe streams to the presenting credential ([404d712](https://github.com/hop-top/poly-kit/commit/404d712ddd75fc45661544e664794315a20ed215))
* **bus:** stream handshake negotiation, peer bounds, reentrant requests ([4ff07ec](https://github.com/hop-top/poly-kit/commit/4ff07ec9f5ebac9c14e8f0435b359ac3738c8144))
* **bus:** strict cloudevents time, base64 and content-type rules ([4f0795f](https://github.com/hop-top/poly-kit/commit/4f0795f261f39337c0dd86cb3e1bb514c68be735))
* **bus:** unmask negative handshake vectors, stale-ack race, forgotten peers ([58d3e32](https://github.com/hop-top/poly-kit/commit/58d3e32697770ab163162e4d82e2786c40f00bff))
* **bus:** wake a reconnect loop's backoff wait for user requests ([41d998d](https://github.com/hop-top/poly-kit/commit/41d998d4e4e56fd50353cbf252280d20da4f69a3))
* **bus:** workspace id on the wire ([a20fe75](https://github.com/hop-top/poly-kit/commit/a20fe75f2ae467765a8b9dd7b6c6e12d05c070b1))
* **cli:** attached-only optional flag values; escaping corpus in completion specs ([4000ef0](https://github.com/hop-top/poly-kit/commit/4000ef0f3d8108be00452d8600b4e65abe877291))
* **cli:** kit/args grammar shared with cmdreflect; completion-spec index links ([2874f3f](https://github.com/hop-top/poly-kit/commit/2874f3f9cfdc77e16ac623a031a9ed3a17ae8c6b))
* **cli:** peers test pins the reserved peer group ([3c018f0](https://github.com/hop-top/poly-kit/commit/3c018f0e022e32f5827f395bf96b524b6d84b344))
* **cli:** usage bin cannot close its tera raw block ([19ea93b](https://github.com/hop-top/poly-kit/commit/19ea93b57d1bbdf24217978f1ef4bd002d856669))
* **cmdsurface:** bound post-exit drain of an orphan that never pauses ([bcaf472](https://github.com/hop-top/poly-kit/commit/bcaf4721eac9f1f9c3b40ad68362468fd0a95dee))
* **cmdsurface:** drain subprocess output in runner, not os/exec ([f05a2ce](https://github.com/hop-top/poly-kit/commit/f05a2ceb2f45ade13da8235139d6dd20a496895d))
* **cmdsurface:** free WS request id before its terminal frame ([11ad1fb](https://github.com/hop-top/poly-kit/commit/11ad1fbe4a92122b0a5b63bf6fe4b20542cdd409))
* **cmdsurface:** keep draining Stream output past 1MiB lines ([027fb07](https://github.com/hop-top/poly-kit/commit/027fb074adbb414255e009283de0a8d8a98a7d8e))
* **cmdsurface:** keep draining Stream output past 1MiB lines ([1ec97fb](https://github.com/hop-top/poly-kit/commit/1ec97fbc29b64eabac1e83c4f7a87e7d0963f194))
* **cmdsurface:** keep draining Stream output past 1MiB lines ([#578](https://github.com/hop-top/poly-kit/issues/578)) ([027fb07](https://github.com/hop-top/poly-kit/commit/027fb074adbb414255e009283de0a8d8a98a7d8e))
* **cmdsurface:** WS request id lifetime, bounded runner output drain ([1eedffd](https://github.com/hop-top/poly-kit/commit/1eedffdc9292cac44cf9fe47af3f95a3b84bb90d))
* **cmdsurface:** WS request id lifetime, bounded runner output drain ([#571](https://github.com/hop-top/poly-kit/issues/571)) ([1eedffd](https://github.com/hop-top/poly-kit/commit/1eedffdc9292cac44cf9fe47af3f95a3b84bb90d))
* **config:** private registry file and redacted source token ([d9eb564](https://github.com/hop-top/poly-kit/commit/d9eb5643f637b7eda8c071eb8687338b940f1efc))
* **conform:** render .tmpl templates like scaffold, validate inputs ([2c0c93f](https://github.com/hop-top/poly-kit/commit/2c0c93f5e6d11327a1cf61e3e54da72585792996))
* **conform:** render .tmpl templates like scaffold, validate inputs ([#565](https://github.com/hop-top/poly-kit/issues/565)) ([2c0c93f](https://github.com/hop-top/poly-kit/commit/2c0c93f5e6d11327a1cf61e3e54da72585792996))
* **conform:** validate repo-derived names, escape token values ([c91affa](https://github.com/hop-top/poly-kit/commit/c91affacf83c9755d6773bc733ac4a0958078b77))
* **consent:** deny-wins across grant and legacy telemetry records ([f23c935](https://github.com/hop-top/poly-kit/commit/f23c9357f3fb88f8b36da88656aa4ba52c50843b))
* **consent:** publish unknown audit events under their own topic ([a4e2634](https://github.com/hop-top/poly-kit/commit/a4e263409f612135a30dca89380c8614aa26c972))
* **console:** reflect.Pointer over deprecated reflect.Ptr ([0770652](https://github.com/hop-top/poly-kit/commit/07706528b8b9978429cb6395604a0b1f69943e44))
* **deps:** kit-rs typeid on type-safe-id, drops block-buffer 0.10 ([c211f2f](https://github.com/hop-top/poly-kit/commit/c211f2fcb9090147b8905f0f44adf86224816247))
* **deps:** npm lockfile advisories ([2950eb5](https://github.com/hop-top/poly-kit/commit/2950eb594c6c0a27846828c82d63b442cad12181))
* **deps:** py lockfile advisories ([fec8ef8](https://github.com/hop-top/poly-kit/commit/fec8ef848c691937574bbaed730fc3fa7a9d952c))
* **devcontainer:** build with flakes enabled from a workdir ([7a08a3e](https://github.com/hop-top/poly-kit/commit/7a08a3e961412afe767391ac45cd57457bdffa50))
* **devcontainer:** drop removed nodePackages set ([2955db7](https://github.com/hop-top/poly-kit/commit/2955db70e572916e2ada659e0a1225549b6beb2c))
* **domain:** strict statemachine-v1 runners, wasm smoke test in CI ([0c16609](https://github.com/hop-top/poly-kit/commit/0c16609c2cbc418d90447f2ad5b972fcc693ac0c))
* **examples:** probe/py loads kit from sdk/py ([2e99099](https://github.com/hop-top/poly-kit/commit/2e99099fedce21858ed5d824feac4f08992795ac))
* **examples:** spaced/ts test + lint tooling ([a6f6eab](https://github.com/hop-top/poly-kit/commit/a6f6eab3e9b4b8db29dfac516ada9e927f32067c))
* **gitignore:** keep tracker state out of git hop worktree copy ([11c7c6e](https://github.com/hop-top/poly-kit/commit/11c7c6eeb694758d1d59e413ecae719fb0cfa3e0))
* **go/llm:** openai refuses redirects, scrubs echoed key ([1d3c7a0](https://github.com/hop-top/poly-kit/commit/1d3c7a05837bea8512ebba7138483f164387a5ac))
* **hooks:** pre-push re-runs under bash when shell lacks read -t ([21282cf](https://github.com/hop-top/poly-kit/commit/21282cfaac472a52f32b18ab69cb365f0c89dabf))
* **lint:** lint-go module lookup under pipefail ([7b3226b](https://github.com/hop-top/poly-kit/commit/7b3226b1a1e0ac17bf0f9cd6a1a6593589ae9dd5))
* **lint:** pass --full-on-delete through lint-changed.sh ([2e402b4](https://github.com/hop-top/poly-kit/commit/2e402b4425db9bd9035153b10a3fe8c7c3e92379))
* **lint:** pass package dirs, not import paths, to golangci-lint ([22b6140](https://github.com/hop-top/poly-kit/commit/22b6140c48b5115e119b3fbc42cd961d2378e215))
* **llm:** cap server-supplied retry-after ([4d17f26](https://github.com/hop-top/poly-kit/commit/4d17f26fd86f0aa82cd4c2e4348debea546b9b2a))
* **llm:** fail-closed key context and member order in argument redaction ([35db228](https://github.com/hop-top/poly-kit/commit/35db228b798e947fc97fd530306930192401a5ce))
* **llm:** fail-closed redaction of tool-call arguments ([85aa681](https://github.com/hop-top/poly-kit/commit/85aa681f0fea28ef2d312006140702c5a7b1f450))
* **llm:** guard every credential by endpoint origin ([b9076c1](https://github.com/hop-top/poly-kit/commit/b9076c1eccd124743ad48e285e4663fcc70d1519))
* **llm:** guard URL media fetches against SSRF ([ebb2d20](https://github.com/hop-top/poly-kit/commit/ebb2d20d07515e309ff4a675de058a20ad94b5a9))
* **llm:** harden anthropic streams, bodies and redirects ([64c801d](https://github.com/hop-top/poly-kit/commit/64c801ddf97c99d109255d88fceaf4d2b2ee0f38))
* **llm:** keep provider keys off untrusted endpoints, bound retry-after ([9ef8b6d](https://github.com/hop-top/poly-kit/commit/9ef8b6d1f63b974c2fe66301aca128547753bbbe))
* **llm:** parse endpoints with the client's URL parser ([27a6589](https://github.com/hop-top/poly-kit/commit/27a658902402bb29b4688db211042e1039ed61f7))
* **llm:** redact tool-call arguments on decoded JSON strings ([792ad67](https://github.com/hop-top/poly-kit/commit/792ad67dd0e4fb773e51706cbcf9fa2457d5948c))
* **llm:** redaction fallback is a fixed placeholder ([c8478f4](https://github.com/hop-top/poly-kit/commit/c8478f4b9647c734f2834f939f6141ac990818ff))
* **llm:** send anthropic media urls as url sources; media_fetch vectors ([c1600dd](https://github.com/hop-top/poly-kit/commit/c1600dd6ad41a40e10fac7d08b644abbbc8af727))
* **llm:** send credentials only to trusted endpoint origins ([4cf2caf](https://github.com/hop-top/poly-kit/commit/4cf2caf9aa4fd859fd941e5a324c033d3d47653a))
* **llm:** send credentials only to trusted endpoint origins; cap retry-after ([#549](https://github.com/hop-top/poly-kit/issues/549)) ([91c029a](https://github.com/hop-top/poly-kit/commit/91c029a204f742503479b6c8eaa94ced044ab623))
* **llm:** send empty input schema for parameterless tools ([733c9a6](https://github.com/hop-top/poly-kit/commit/733c9a6e96024da5db4cf5a3c106bf755a0fdee6))
* **netpolicy:** treat a portless bracketed IPv6 loopback as loopback ([cc32d4f](https://github.com/hop-top/poly-kit/commit/cc32d4f21ec517bb016741d007a5a35cd533d731))
* **py:** guard llm URLSource media fetch against SSRF ([ffef3a4](https://github.com/hop-top/poly-kit/commit/ffef3a4309634e8a40d47569ee4d89364aef7e25))
* **rs:** bus publish ignores context like go; go close semantics ([4c29a4a](https://github.com/hop-top/poly-kit/commit/4c29a4aa8a79f0964bcf609e2d1085f6dc54db72))
* **rs:** completion descriptions keep control characters raw ([d50e148](https://github.com/hop-top/poly-kit/commit/d50e148d60172e22c65c7013187b1137a59e89e3))
* **rs:** go-compatible quoting and mode parse shape ([81e75db](https://github.com/hop-top/poly-kit/commit/81e75db27c710ffacb09400725964b3a29dcaa48))
* **rs:** keep provider keys off untrusted endpoints, bound retry-after ([42f99ff](https://github.com/hop-top/poly-kit/commit/42f99fffc825a597fdd06d53cdf01dcee04c8db5))
* **rs:** linear long-line repair, quote context, merge-key duplicates ([82d4d15](https://github.com/hop-top/poly-kit/commit/82d4d159c733d7fe7d1850fdaea694ce92cb5ab3))
* **rs:** linear yaml repair, tab continuations, bom-aware edits ([3c018b2](https://github.com/hop-top/poly-kit/commit/3c018b28ad894844f244d2361254c21586bbf14a))
* **rs:** retry error text and runner strictness ([f462f1b](https://github.com/hop-top/poly-kit/commit/f462f1ba6bdabade6bba58eb65b983acc883bafb))
* **rs:** unsubscribe always drains, context edge parity ([9f66b6d](https://github.com/hop-top/poly-kit/commit/9f66b6d81372f16ca37ba790d4536fc434868ee2))
* **scripts:** pin lookup via here-string, no early-closed pipe ([808eb66](https://github.com/hop-top/poly-kit/commit/808eb669cf21a60fd93abfbeda95ac1fb1d9a55e))
* **serve:** prepare phase before any service starts ([142caab](https://github.com/hop-top/poly-kit/commit/142caab60ae7801595418a09923cdd394b19ddc5))
* **serve:** prepare phase before any service starts ([#576](https://github.com/hop-top/poly-kit/issues/576)) ([142caab](https://github.com/hop-top/poly-kit/commit/142caab60ae7801595418a09923cdd394b19ddc5))
* **service:** build served transports before any service starts ([9173538](https://github.com/hop-top/poly-kit/commit/917353895d95a9e5f51608927e6d4d485e63716f))
* **socket:** answer over-long request line instead of silent close ([8eeec5e](https://github.com/hop-top/poly-kit/commit/8eeec5e3653d838b6401d64ace67eabe79bf8e5a))
* **templates:** cli-go README installs from module root ([11e7f51](https://github.com/hop-top/poly-kit/commit/11e7f51efc3f2a46f42950672601d25e44b22339))
* **templates:** cli-php CI installs PHP 8.4 via setup-php ([35bcb0a](https://github.com/hop-top/poly-kit/commit/35bcb0af6f6a0cf61a812095753728ee7506c93c))
* **templates:** cli-php requires current kit-php and PHP 8.4 ([ca85fa2](https://github.com/hop-top/poly-kit/commit/ca85fa2ba23e9924bd4e8e0cca40a2f65f42a12f))
* **templates:** cli-php starter test passes phpstan level 8 ([3ac6e40](https://github.com/hop-top/poly-kit/commit/3ac6e40d74ff5c92f5782e93b9b48a48f5d93b59))
* **templates:** cli-php symfony/console range matches the SDK ([58ab035](https://github.com/hop-top/poly-kit/commit/58ab035b4b7d5a8d314b103cf71240c0e202bdfb))
* **templates:** cli-py declares kit dependency; sdk/py ships py.typed ([4a490f0](https://github.com/hop-top/poly-kit/commit/4a490f0a75df36508393ebe9ca66d8bcd0e6df53))
* **templates:** cli-rs pins current hop-top-kit, kit-rs release bumps it ([da72dbf](https://github.com/hop-top/poly-kit/commit/da72dbf8bf0a5a9013381a61aa602293cff54d09))
* **templates:** init.sh leaves no helpers in first commit ([8461f7a](https://github.com/hop-top/poly-kit/commit/8461f7a0331b81e03e0388fa6a6a52c668683b9a))
* **templates:** ship cli-ts starter unit test ([ca5fd73](https://github.com/hop-top/poly-kit/commit/ca5fd73ccad237bdcf6ae8c1d4012419db7b6653))
* **templates:** ship lib.sh inside each built template ([a0bae23](https://github.com/hop-top/poly-kit/commit/a0bae23c81c7987ff3315fe38b2773ca46b5e81f))
* **templates:** strip template comments in shell scaffold ([acc1a79](https://github.com/hop-top/poly-kit/commit/acc1a798fd54c856286a30fb9fabc2b34d6507c8))
* **ts/config:** merge nested objects across layers ([0e9a7f4](https://github.com/hop-top/poly-kit/commit/0e9a7f41a4304a7507b140e13492e06ee9a0698f))
* **ts:** routellm base URL precedence matches Go ([16e9cb6](https://github.com/hop-top/poly-kit/commit/16e9cb68283d98090722d3c9109d7f43c64fc7c6))

Full diff: [kit/v0.5.0-beta.1...kit/v0.5.0-beta.2](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.1...kit/v0.5.0-beta.2)

## [0.5.0-beta.1](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.0...kit/v0.5.0-beta.1) (2026-10-20)

The hop-top team is happy to announce Kit 0.5.0-beta.1. This release includes new features and bug fixes.


### ⚠ BREAKING CHANGES

* **cli:** `service status` and `service restart` rows: `ready` is now false for a service the supervisor recorded failed or stopped, whatever its own Ready says; rows gain `state`, `optional`, `reason`, `error` and the table gains STATE, OPTIONAL, REASON, ERROR columns after PID. `service restart` waits only for required services: a failed optional service no longer blocks it, and a failed required one fails it at once with exit 1 instead of exit 6 at --wait.
* **cli:** `token key create|list|revoke` without --service no longer falls back to the api service; with no service under auth.mode: apikey it is refused, exit 2. Pass --service api for the old behaviour.

### Features

* **cli:** failure detail in `service status` ([72c0dd0](https://github.com/hop-top/poly-kit/commit/72c0dd0935cafd5efbeebf4dd8511db319ebd5c3))
* **serve:** WithRunObserver hands each run's record to an outside surface ([abdd78c](https://github.com/hop-top/poly-kit/commit/abdd78c5d4f44caf8fd262652ff80a66792ac6bf))


### Bug Fixes

* **cli:** `service restart` fails when the new run has nothing serving ([4adfe90](https://github.com/hop-top/poly-kit/commit/4adfe90be49c24513476e214a6e66c085386f4ec))
* **cli:** `service restart` settles on a stopped service ([1707f6b](https://github.com/hop-top/poly-kit/commit/1707f6b98b4d49176fe2a3effa8b17257a8c7dfd))
* **cli:** `service restart` waits for required services only ([3bb983d](https://github.com/hop-top/poly-kit/commit/3bb983d0706e972a4c0af45f4e4869b6b7bb1168))
* **cli:** `token key --service socket` is refused ([c3e0ccc](https://github.com/hop-top/poly-kit/commit/c3e0ccc84a2f91924d79194f1bc1838d17ac2580))
* **cli:** `token key --service` refuses unregistered names, warns off-mode ([79b1797](https://github.com/hop-top/poly-kit/commit/79b17978e4fffd61ddf084cfc78a880041365d92))
* **cli:** `token key` opens the store the service reads ([5fbfb4a](https://github.com/hop-top/poly-kit/commit/5fbfb4af27db28a15527152dce45cd639d8d9866))
* **cli:** `token verify` reads the services.* config sources ([8984980](https://github.com/hop-top/poly-kit/commit/8984980555fea4900fc05be299f32a08cdd528a4))
* **cli:** stopped service reads not ready in `service status` ([b3c2b9e](https://github.com/hop-top/poly-kit/commit/b3c2b9e8172f930e06f1118ae3540f2a09837c95))

Full diff: [kit/v0.5.0-beta.0...kit/v0.5.0-beta.1](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-beta.0...kit/v0.5.0-beta.1)

## [0.5.0-beta.0](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.26...kit/v0.5.0-beta.0) (2026-10-20)

The hop-top team is happy to announce Kit 0.5.0-beta.0. This release includes new features and bug fixes.


### ⚠ BREAKING CHANGES

* **cli:** upgrade.MigrateCommand, stage.New, router.Cmd, uri.Command, pkl.NewConfigCommand and Root.AliasCmd trees are kit-reserved wherever mounted: REST does not mount them, rpc answers not_found, MCP lists no such tool, the socket answers NOT_ENABLED. Run them on the command line.
* **cli:** peer (cli.WithPeers) and the alias group (Root.AliasCmd) are now kit-reserved: REST does not mount them, rpc answers not_found, MCP lists no peer.* or alias.* tool, and the socket answers NOT_ENABLED. Trust, block and revoke peers, and manage aliases, on the command line; a tool's own routes calling the trust manager are unaffected.
* **cli:** the socket service no longer runs kit-reserved commands other than help, spec, status and version: quota, audit, token, uri and any command mounted through an option passed to cli.New answer NOT_ENABLED. Run them on the command line, or mount an adopter command after cli.New to serve it over the socket.
* **serve:** services.<name>.optional is a lifecycle key: a service's own flat key of that name is now read by the supervisor, and a non-boolean value is refused at exit 2. serve --list prints a fifth column, OPTIONAL, after READY. A service type that already has an Optional() bool method now declares itself optional by default when it returns true.
* **cli:** a tool with WithAPIKeys or WithIdentity and no WithAPI now has the kit-reserved top-level token command; rename an adopter command named token. The socket service no longer runs token leaves (NOT_ENABLED); run token on the command line.

### Features

* **cli:** mount token from key sources alone; socket withholds it ([de524a6](https://github.com/hop-top/poly-kit/commit/de524a6e904a538822e28ba081fea0e2fb335a7e))
* **serve:** concurrent release, written-off goroutines, selector default ([2ee7b5e](https://github.com/hop-top/poly-kit/commit/2ee7b5ed943b9756b44124eacf7aa3cc8a74f758))
* **serve:** optional services survive their own failure ([f0a261f](https://github.com/hop-top/poly-kit/commit/f0a261f41e9c26572651df491bde0a73577dfd39))


### Bug Fixes

* **cli:** kit management trees reserve themselves ([5bbe217](https://github.com/hop-top/poly-kit/commit/5bbe217eea8190db90085f1de163976752588e2b))
* **cli:** reserve peer and alias so no served surface runs them ([dfa60d7](https://github.com/hop-top/poly-kit/commit/dfa60d7630d2842e72abc5f4928792e5a5b9d9af))
* **cli:** socket withholds every reserved verb but introspection ([dfa227d](https://github.com/hop-top/poly-kit/commit/dfa227dfa2c40ba87390fa10facd56a7813ab8b7))
* **cli:** timeout flags reach an unconfigured service under the selector ([dc27b3e](https://github.com/hop-top/poly-kit/commit/dc27b3ebca8ee0b0c983abc176b2f0cd345d910d))
* **release:** keep mcp-tasks commits out of kit ([dba2c35](https://github.com/hop-top/poly-kit/commit/dba2c355571f2e348f60d4df82a6cd63d77a7552))
* **serve:** one shutdown deadline; a release is capped at it ([768d8c7](https://github.com/hop-top/poly-kit/commit/768d8c76e56a0a74e1c0979771978e16a7f87975))
* **serve:** release Stop keeps its budget; fail-fast ends a release wait ([92812c2](https://github.com/hop-top/poly-kit/commit/92812c283cb9b68253f4aacace8c062cde202f0d))

Full diff: [kit/v0.5.0-alpha.26...kit/v0.5.0-beta.0](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.26...kit/v0.5.0-beta.0)

## [0.5.0-alpha.26](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.25...kit/v0.5.0-alpha.26) (2026-10-17)

The hop-top team is happy to announce Kit 0.5.0-alpha.26. This release includes maintenance release with bug fixes.


### ⚠ BREAKING CHANGES

* **sqlstore:** `BackupBeforeMigrate` default backup names include the database file's extension (app.db.pre-v3.20260101-000000.bak, was app.pre-v3.20260101-000000.bak). Callers locating backups by name must match the new prefix; `WithNaming` restores any other scheme.

### Bug Fixes

* **sqlstore:** `Restore` drops stale WAL sidecars, fsyncs dir ([57f9f1a](https://github.com/hop-top/poly-kit/commit/57f9f1a9c1bc13e849799f0085222e3c537cd9bf))
* **sqlstore:** consistent `BackupBeforeMigrate` snapshot via VACUUM INTO ([1a1a82f](https://github.com/hop-top/poly-kit/commit/1a1a82ffd26b3a7cc0ac36ff523075b520a3015e))
* **sqlstore:** default backup name keeps db extension ([a80e167](https://github.com/hop-top/poly-kit/commit/a80e167d4d4c86fd02c5e60d1770b8c45d6a56e9))

Full diff: [kit/v0.5.0-alpha.25...kit/v0.5.0-alpha.26](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.25...kit/v0.5.0-alpha.26)

## [0.5.0-alpha.25](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.24...kit/v0.5.0-alpha.25) (2026-10-12)

The hop-top team is happy to announce Kit 0.5.0-alpha.25. This release includes new features and bug fixes.


### ⚠ BREAKING CHANGES

* **cli:** kit's serve command moves to `<tool> service start`; `serve --list` becomes `service list`; `service start` has no `--list`; root `serve` is a hidden deprecated alias removed after one release; served discovery lists `serve` as hidden-internal and the `service` leaves as withheld; code finding the serve command by name must use `Root.ServeCommand`.

### Features

* **cli:** `kit/withhold-from` keeps a command off named served surfaces ([1795be2](https://github.com/hop-top/poly-kit/commit/1795be25be89437a461539a7582cc8130833484c))
* **cli:** `service restart` drains and re-executes in place ([e49786b](https://github.com/hop-top/poly-kit/commit/e49786ba04bff609c5e3a9c8c89a322662cbacab))
* **cli:** `service` group for the service lifecycle ([2407f11](https://github.com/hop-top/poly-kit/commit/2407f118483d29fed5836247774a53d478b58260))
* **cli:** tool status sections in `service status` ([0045d96](https://github.com/hop-top/poly-kit/commit/0045d9648888ffd2d142b89545b6eefe26e47a92))


### Bug Fixes

* **cli:** `WithOwnServiceConfig` stops serve re-reading config sources ([b6e9412](https://github.com/hop-top/poly-kit/commit/b6e9412c26cd61d1f305be4bbeae29a98a0b19e3))
* **cli:** scope the `service` control socket per instance; refuse a taken one ([8940adf](https://github.com/hop-top/poly-kit/commit/8940adfa14019f7a16226b724518749f72cb1814))
* **cmdsurface:** one `InProcessRunner` lock per tree, shared across services ([2ad79e5](https://github.com/hop-top/poly-kit/commit/2ad79e5bd26dcae28053cad13c959236c6816181))

Full diff: [kit/v0.5.0-alpha.24...kit/v0.5.0-alpha.25](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.24...kit/v0.5.0-alpha.25)

## [0.5.0-alpha.24](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.23...kit/v0.5.0-alpha.24) (2026-10-01)

The hop-top team is happy to announce Kit 0.5.0-alpha.24. This release includes new features and bug fixes.


### Features

* **llm:** ResolveAPIKey reports where a provider key came from ([c86c146](https://github.com/hop-top/poly-kit/commit/c86c146dbfa4f0d20ebd5ed8df575a5968653466))


### Bug Fixes

* **cli:** kit's write leaves preview under --dry-run ([23012bb](https://github.com/hop-top/poly-kit/commit/23012bbc97aa56b30eb2ac9387dfa51cadaed06e))
* **cli:** side-effect tier on every kit-shipped leaf ([5588776](https://github.com/hop-top/poly-kit/commit/5588776309559be8e6d1f94fe2b0dfbbf5fabdab))
* **cli:** skip confirm gate only on a dry run kit applied ([778a3cb](https://github.com/hop-top/poly-kit/commit/778a3cb643ffc2c91c9ab3f3608b40bb9417a54a))
* **kit:** engine prepare hook only for the root serve command ([bbe53b0](https://github.com/hop-top/poly-kit/commit/bbe53b01a42b4a63916cd71778a6fa96d85fafb6))
* **llm/openai:** host form outranks LLM_BASE_URL in LoadConfig too ([03a7697](https://github.com/hop-top/poly-kit/commit/03a7697fde5530b80e23511150501276b98250d5))
* **llm/openai:** host-form URI reaches self-hosted server under /v1 ([ae00c5b](https://github.com/hop-top/poly-kit/commit/ae00c5b029fd31f693704c58ff910bc75ecede87))
* **llm:** alias-aware llm.yaml provider block lookup ([2f9095b](https://github.com/hop-top/poly-kit/commit/2f9095bb984fbb352a615f0139e0baaf7e332fdf))
* **llm:** blank provider key counts as unset at every source ([9293132](https://github.com/hop-top/poly-kit/commit/9293132a9c1561318048404d98789adca728033b))
* **llm:** mask credentials in URI and URL errors ([6419904](https://github.com/hop-top/poly-kit/commit/64199044e5bfddb9605fb052be0b466912db863e))
* **llm:** ollama and triton send optional key as bearer token ([7d52f43](https://github.com/hop-top/poly-kit/commit/7d52f4397d5a94b0da1dace9fff7a296c2465592))
* **llm:** one key and base URL precedence for LoadConfig, ApplyAPIKey and SecretFor ([daa309e](https://github.com/hop-top/poly-kit/commit/daa309e115b30396b8f11701686b8229f1add604))
* **llm:** reject unparseable SDK base URL with URL masked ([4a8f00c](https://github.com/hop-top/poly-kit/commit/4a8f00c2eefe8b9db291c255d40912f52631f177))
* **llm:** secret-store backend error no longer fails key resolution ([1bc4d81](https://github.com/hop-top/poly-kit/commit/1bc4d81280df3f777f4f51f11dec90a2571f24ee))

Full diff: [kit/v0.5.0-alpha.23...kit/v0.5.0-alpha.24](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.23...kit/v0.5.0-alpha.24)

## [0.5.0-alpha.23](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.22...kit/v0.5.0-alpha.23) (2026-10-01)

The hop-top team is happy to announce Kit 0.5.0-alpha.23. This release includes maintenance release with bug fixes.


### Bug Fixes

* **llm/google:** send API key in x-goog-api-key header ([f9227df](https://github.com/hop-top/poly-kit/commit/f9227df4b8496b27acd15ff5c1bf0d95e4dfc11d))
* **llm:** append /v1 to lmstudio base URLs lacking it ([2e8e20a](https://github.com/hop-top/poly-kit/commit/2e8e20ada30717898714782458484c834fae43d7))
* **netpolicy:** omit query, fragment, userinfo from offline refusal ([000b736](https://github.com/hop-top/poly-kit/commit/000b736d6325ff7c24b1d972b24fbf92ac3f753b))
* **php:** omit query, fragment, userinfo from offline refusal ([668bc0a](https://github.com/hop-top/poly-kit/commit/668bc0a33cca5ec46eb15bf98bafd0245c28ddb8))
* **storage/kv/etcd:** drop userinfo from endpoint dial target ([c2dd98d](https://github.com/hop-top/poly-kit/commit/c2dd98de0b6ebb5bbfdc3e1608bf2f14c09c32ef))
* **storage/kv/etcd:** reject schemeless endpoint with userinfo ([b621dc1](https://github.com/hop-top/poly-kit/commit/b621dc13b3dc33f96fdc26a0c2ab391751c8c43e))
* **ts:** omit query, fragment, userinfo from offline refusal ([b64cb25](https://github.com/hop-top/poly-kit/commit/b64cb25f79503a0874f56759081379d3644b1ab4))

Full diff: [kit/v0.5.0-alpha.22...kit/v0.5.0-alpha.23](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.22...kit/v0.5.0-alpha.23)

## [0.5.0-alpha.22](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.21...kit/v0.5.0-alpha.22) (2026-09-30)

The hop-top team is happy to announce Kit 0.5.0-alpha.22. This release includes new features.


### Features

* **llm:** provider keys, aliases and routing from aim provider facts ([e4644f8](https://github.com/hop-top/poly-kit/commit/e4644f86d5c4a2456f32b6d7b4e3cb4e55519a26))

Full diff: [kit/v0.5.0-alpha.21...kit/v0.5.0-alpha.22](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.21...kit/v0.5.0-alpha.22)

## [0.5.0-alpha.21](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.20...kit/v0.5.0-alpha.21) (2026-09-30)

The hop-top team is happy to announce Kit 0.5.0-alpha.21. This release includes maintenance release with bug fixes.


### Bug Fixes

* **cli:** alias add/delete render the affected entry ([0e26003](https://github.com/hop-top/poly-kit/commit/0e260038e66fefe7e7d47027862c2c73a512bf3b))
* **cli:** declare output schema for alias listings ([c359773](https://github.com/hop-top/poly-kit/commit/c35977373263257ed22303e6dbafe45342898a5c))
* **cli:** declare output schema for peer list ([6882cca](https://github.com/hop-top/poly-kit/commit/6882ccade098c41220fa447bf64ae85d9706c549))
* **cli:** declare output schemas for token commands ([21e9f78](https://github.com/hop-top/poly-kit/commit/21e9f781714e80eddcd71de774e99d4c55f182f8))
* **cli:** peer trust/block/revoke render result; empty list renders [] ([710e0c6](https://github.com/hop-top/poly-kit/commit/710e0c6e0fdfbe48829da05ca2425202b0ed1ea8))
* **cli:** quota reset renders {reset} via output.Dispatch ([4b146f8](https://github.com/hop-top/poly-kit/commit/4b146f8a58607047401ffe8049f67cbe7eb4daac))
* **cli:** serve --list renders rows via output.Dispatch ([dbb246d](https://github.com/hop-top/poly-kit/commit/dbb246d455ec19c64eab61a65136b531563fd92d))
* **cli:** structured output for token create, key create, key revoke ([67a7168](https://github.com/hop-top/poly-kit/commit/67a7168d22bb62fcb0a543e095f7b2748d37bce4))
* **toolspec:** declare output schema for spec coverage ([d322b2a](https://github.com/hop-top/poly-kit/commit/d322b2a09813781681820a1724dd11bd266cdb89))
* **uri:** declare output schemas for structured leaves ([be65bcd](https://github.com/hop-top/poly-kit/commit/be65bcd294cfb2f2ee3896a87103a675502656b0))

Full diff: [kit/v0.5.0-alpha.20...kit/v0.5.0-alpha.21](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.20...kit/v0.5.0-alpha.21)

## [0.5.0-alpha.20](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.19...kit/v0.5.0-alpha.20) (2026-09-30)

The hop-top team is happy to announce Kit 0.5.0-alpha.20. This release includes new features and bug fixes.


### Features

* **llm:** resolve provider keys and apply them to model URIs ([7c83952](https://github.com/hop-top/poly-kit/commit/7c8395213e314d41a1d2c8682ee531e904997b33))


### Bug Fixes

* **llm:** default lmstudio scheme to LM Studio's local server ([abb3264](https://github.com/hop-top/poly-kit/commit/abb326452feaabe320e634bfc25ac02a498d152d))
* **llm:** honour ANTHROPIC_WORKSPACE_ID in the anthropic adapter ([b722f79](https://github.com/hop-top/poly-kit/commit/b722f79b8c40b68bfaffdf1253c0cb530427533b))
* **llm:** register the ollama scheme on import ([a381172](https://github.com/hop-top/poly-kit/commit/a3811725f58602b9969a39a9b1a8f70c16cd61cc))
* **llm:** round-trip Gemini thought signatures on tool calls ([8a8fe3d](https://github.com/hop-top/poly-kit/commit/8a8fe3d4ac85211bb413bca7af1f8181925bd5ef))

Full diff: [kit/v0.5.0-alpha.19...kit/v0.5.0-alpha.20](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.19...kit/v0.5.0-alpha.20)

## [0.5.0-alpha.19](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.18...kit/v0.5.0-alpha.19) (2026-09-30)

The hop-top team is happy to announce Kit 0.5.0-alpha.19. This release includes new features and bug fixes.


### ⚠ BREAKING CHANGES

* **kit-init:** `kit init` no longer writes `release-<lang>-caller.yml`; it writes `.github/workflows/publish.yml` instead, and re-running it removes unedited kit-generated per-runtime release callers.
* **kit-init:** `kit init --runtime go` no longer writes `.github/workflows/release-go-caller.yml`, and re-running it removes an unedited kit-generated copy.

### Features

* **kit-init:** bare `v<version>` tags for Go packages, create release labels on new repos ([16c38e7](https://github.com/hop-top/poly-kit/commit/16c38e7b73181045639e4bc60fa3932ca4c39cd7))
* **kit-init:** one `publish.yml` replaces the per-runtime release callers ([ef32509](https://github.com/hop-top/poly-kit/commit/ef32509b12cf699c58905761aa64c45ce3561db8))
* **kit-init:** render release-please caller for the hop-top/.github reusable workflow ([1f4818f](https://github.com/hop-top/poly-kit/commit/1f4818f4e60cb1015382bb6cc94a485b03d4a0e6))
* **kit-init:** stop rendering `release-go-caller.yml`; retire kit-managed copies ([ffdb4c0](https://github.com/hop-top/poly-kit/commit/ffdb4c01e652e361cf551756676e7fb8eed90c7d))
* **kit-init:** write a starter release-please config + manifest ([6203d67](https://github.com/hop-top/poly-kit/commit/6203d6781b4e7d24f2f9f84d3b284fc6095be1ca))
* **py:** carry tool-call linkage and parts through llm Message ([4be6ea0](https://github.com/hop-top/poly-kit/commit/4be6ea0bdac1c0c2dfec2e5439fbd6672a5cbc13))
* **ts:** tool-call linkage and content parts on llm Message ([1904790](https://github.com/hop-top/poly-kit/commit/19047905c00bec3adae2352932c8d397a04aa67e))


### Bug Fixes

* **kit-init:** keep mirror-published Go packages in `publish.yml` ([9d15bfa](https://github.com/hop-top/poly-kit/commit/9d15bfa210e5ef45222fcb1f54e80970937daaab))
* **llm:** carry tool-call linkage through Message and adapters ([89473c2](https://github.com/hop-top/poly-kit/commit/89473c2eba2a2714efa8bfd29d4921db02fcf895))

Full diff: [kit/v0.5.0-alpha.18...kit/v0.5.0-alpha.19](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.18...kit/v0.5.0-alpha.19)

## [0.5.0-alpha.18](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.17...kit/v0.5.0-alpha.18) (2026-09-30)

The hop-top team is happy to announce Kit 0.5.0-alpha.18. This release includes new features.


### Features

* **ext:** expose full --ext-info payload from discovery ([45b5f54](https://github.com/hop-top/poly-kit/commit/45b5f54b21cb7bb6a958c96bc98aaf7b7225ef0e))
* **scope:** add Policy.CheckLexical for rules as written ([3ffdfff](https://github.com/hop-top/poly-kit/commit/3ffdfffac7407e92fa0da4e2c166dfc087d8cdc3))
* **scope:** per-op allow/deny entries in scope.yaml ([47a388d](https://github.com/hop-top/poly-kit/commit/47a388d59b89052be94db8c19f4a2dbd7bf3f06b))

Full diff: [kit/v0.5.0-alpha.17...kit/v0.5.0-alpha.18](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.17...kit/v0.5.0-alpha.18)

## [0.5.0-alpha.17](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.16...kit/v0.5.0-alpha.17) (2026-09-29)

The hop-top team is happy to announce Kit 0.5.0-alpha.17. This release includes new features and bug fixes.


### ⚠ BREAKING CHANGES

* **deps:** Go module graph moves `github.com/restatedev/sdk-go` from 0.24 to 1.1 (minimum version selection lifts adopters that import restate directly): restate 1.0 breaking changes apply to their own code (`TerminalError` is a type; testing module split out). `github.com/invopop/jsonschema` 0.14 swaps its ordered-map type and changes reflection for `omitzero` and `json:",string"` fields for adopters reflecting schemas themselves. Migration: follow restate's 1.0 upgrade notes; re-check reflected schemas.
* **engine-ts:** `ts-kit-engine` declares `engines.node >=22.12` (was `>=20`). Migration: run on Node 22.12+ or 24.
* **deps:** RPC telemetry from `observability.RPCInterceptor` follows OTel RPC semconv 1.43, no opt-out. `rpc.server.call.duration` (s) replaces `rpc.server.duration` (ms); `rpc.server.request.size`, `rpc.server.response.size`, `rpc.server.requests_per_rpc`, `rpc.server.responses_per_rpc` removed; `rpc.system` -> `rpc.system.name` (value `connect_rpc` -> `connectrpc`); `rpc.method` fully qualified (`cmdsurface.v1.Commands/Invoke`), `rpc.service` removed; `rpc.response.status_code` replaces the gRPC/Connect code attributes. Migration: move dashboards and alerts to the new names.
* **ts:** `@hop-top/kit` requires Node >=22.12. `commander` 15 and `@clack/prompts` 1.x ship ESM-only; CJS dist loads them via require(esm), unflagged from Node 22.12 (commander itself declares >=22.12). Node 20 EOL 2026-04-30. Older runtimes: `@hop-top/kit`, `./cli`, `./alias`, `./tui` throw ERR_REQUIRE_ESM. Migration: upgrade to Node 22.12+ or 24; TS consumers on `module: node16` without `skipLibCheck` move to `nodenext` or `bundler`.
* **deps:** otelhttp 0.70 emits only stable HTTP semconv. Scraped names change: `http_server_duration_milliseconds` -> `http_server_request_duration_seconds`, `http_server_request_size_bytes_total` / `http_server_response_size_bytes_total` -> `http_server_request_body_size_bytes` / `http_server_response_body_size_bytes` histograms. `OTEL_SEMCONV_STABILITY_OPT_IN` no longer applies. Migration: move dashboards and alerts to the new names.

### Features

* **go:** `Root.IsQuiet()` accessor next to `VerboseCount()` ([0c2526a](https://github.com/hop-top/poly-kit/commit/0c2526a36590b1df37a6d23251cdce09f4481efa))
* **py:** `to_typer_autocompletion` completion bridge ([e03e805](https://github.com/hop-top/poly-kit/commit/e03e805f2cd6a99f2273ea3da99eef7e81a08940))
* **py:** public `is_quiet()` accessor next to `verbose_count()` ([0cd6ec0](https://github.com/hop-top/poly-kit/commit/0cd6ec0f0b11f710cd043cc5e6bb8567fc83b814))
* **release:** ship kit binaries for engine SDK auto-download ([9ff1653](https://github.com/hop-top/poly-kit/commit/9ff1653ff5cd3ff994d4b59e866d9c44ff2f6421))
* **ts:** `isQuiet(cmd)` accessor next to `verboseCount(cmd)` ([faa6776](https://github.com/hop-top/poly-kit/commit/faa6776ef07df6230cf1aeaf2dac6751b4cd2503))


### Bug Fixes

* **engine-py:** extract only the kit binary from release archives ([84b1ad6](https://github.com/hop-top/poly-kit/commit/84b1ad6c507efc9bc0d889f4794099a588958e84))
* **engine-py:** fail closed when kit binary checksums unavailable ([9a3e28a](https://github.com/hop-top/poly-kit/commit/9a3e28a842475593b84b10d90713b6a46e06c6d8))
* **engine-py:** narrow kit version-probe exception handling ([71377b8](https://github.com/hop-top/poly-kit/commit/71377b8a7f3fa1ed3ffb939e292fc0149f8c6295))
* **engine-ts:** extract only the kit binary, without a shell ([2cfe052](https://github.com/hop-top/poly-kit/commit/2cfe0521878443a3f9486c2e64f7d1cca44cf9a2))
* **engine-ts:** fail closed when kit binary checksums unavailable ([dd1a465](https://github.com/hop-top/poly-kit/commit/dd1a4656051d01e3585ef19d19b944cda109e7d5))
* **engine-ts:** run kit install on npm postinstall ([2837a80](https://github.com/hop-top/poly-kit/commit/2837a8033862eefcaa25048a3efe0a1ff11c0bd1))
* **llm:** keep anthropic adapter off SDK credential autoload ([fb77f7e](https://github.com/hop-top/poly-kit/commit/fb77f7ea684f980acd6da61902557617515d74df))
* **py:** build Click objects from the layer typer runs on ([a4d2a20](https://github.com/hop-top/poly-kit/commit/a4d2a208f2986e9dedbc15902540cee72378166b))
* **py:** read root `--quiet` from typer-injected context in spaced ([02e470b](https://github.com/hop-top/poly-kit/commit/02e470bee215afb4c4a1f516cec0fc7fd5680994))
* **scripts:** enforce full node floor in preflight ([7c144f4](https://github.com/hop-top/poly-kit/commit/7c144f42b52fef42cffeea01b60c6409727b70a7))
* **templates:** allow cli-ts dependency builds under pnpm 11 ([c2d9567](https://github.com/hop-top/poly-kit/commit/c2d9567ea590f5c0a357616430c5f1aca1c78c06))
* **templates:** declare `@hop-top/kit` in cli-ts scaffold ([b2efb07](https://github.com/hop-top/poly-kit/commit/b2efb077f55e1327847a0993556938396f8fe53e))
* **templates:** move cli-ts scaffold to commander 15 + node &gt;=22.12 ([8ebe6f3](https://github.com/hop-top/poly-kit/commit/8ebe6f3aa812f90888e5c10ab141b879c9ba86f5))
* **ts:** declare `@types/better-sqlite3` as optional peer ([8f62908](https://github.com/hop-top/poly-kit/commit/8f6290870013c60ad9abe6df6aec816fb90883d1))


### Build

* **deps:** bump Go deps ([d88c618](https://github.com/hop-top/poly-kit/commit/d88c618de630876d63dfcbecf1cc5f8eb71acdd1))
* **deps:** bump Go modules; otel 1.46, otelhttp stable HTTP metrics ([c0a2b21](https://github.com/hop-top/poly-kit/commit/c0a2b215c065cf1716271634957ac60e591b66f5))
* **deps:** bump otelconnect 0.10; RPC metrics on semconv 1.43 ([99a07ed](https://github.com/hop-top/poly-kit/commit/99a07ed61380203f87ba89ebb9f1909336504d48))
* **engine-ts:** require node &gt;=22.12 in ts-kit-engine ([684eaa1](https://github.com/hop-top/poly-kit/commit/684eaa157d5d7b38c66018055d7257e4855fe680))
* **ts:** require node &gt;=22.12; bump commander 15 ([68905f6](https://github.com/hop-top/poly-kit/commit/68905f6f0c664f56994508fdd8f4779f627ae565))

Full diff: [kit/v0.5.0-alpha.16...kit/v0.5.0-alpha.17](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.16...kit/v0.5.0-alpha.17)

## [0.5.0-alpha.16](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.15...kit/v0.5.0-alpha.16) (2026-09-29)

The hop-top team is happy to announce Kit 0.5.0-alpha.16. This release includes new features and bug fixes.


### ⚠ BREAKING CHANGES

* **serve:** services.<svc>.cors.* and services.all.cors.* were accepted and ignored; they are now applied on the api, mcp and rpc listeners and validated, and cors is a reserved block under every service. A config carrying stale cors keys either takes effect or is refused at exit 2; remove the keys or fix them to the block's shape.
* **api:** api.CORS answers only real preflights; an OPTIONS without Access-Control-Request-Method now reaches the handler instead of a blanket 204. A "*" grant answers Access-Control-Allow-Origin: * rather than echoing the origin, and Access-Control-Allow-Credentials is sent to granted origins only. Routers relying on the blanket OPTIONS answer route OPTIONS themselves.
* **cli:** services.socket.auth.mode was never read; any value but peer (mtls included) is now refused at serve validation with exit 2. Migration: remove services.socket.auth.mode, or set it to peer.
* **serve:** a non-loopback api, rpc or mcp service with no --policy no longer fails validation; it starts and enforces kit-default, so unauthenticated callers can no longer write and destructive commands without a kit/permissions annotation are refused to everyone. Migration: name a --policy with the rules you want, or set services.<svc>.insecure_no_policy: true (APIConfig/rpcserve.Config/mcpserve.Config.InsecureNoPolicy, --insecure-no-policy for api) to keep an unbounded surface; add kit/permissions to destructive commands meant to run remotely under kit-default.
* **policy:** a policy class entry now also governs its expanded tiers: `write: []` refuses write-local and write-shared commands, `destructive: []` refuses destructive-local and destructive-shared ones, on the CLI and on served surfaces. Policies that relied on the old literal match must add explicit entries (e.g. `write-shared: ["*"]`). Discovery for a verified caller now lists commands the caller would be refused as invocable=false; clients treating the listing as caller-independent should re-read it per credential.
* **cli:** a tool with WithAPI and WithIdentity now gets the kit-reserved top-level token command even without APIConfig.Auth; rename an adopter command named token.
* **cmdsurface:** callers on a transport-established surface (owner-only socket, stdio, cron, IAM-signed Lambda) share one idempotency scope and one rate-limit bucket per transport whatever Caller they claim. To separate them, install a verifier (SocketConfig.Auth) so the caller is established by it.
* **cli:** a kit-shipped service now refuses a call that finds every in-flight slot taken and 64 calls already queued, with 503 overloaded and Retry-After (Connect Unavailable, socket OVERLOADED, MCP isError). Without cli.WithRootFactory one call runs at a time, so more than 65 concurrent callers see refusals where they used to wait. To keep the previous unbounded wait set services.all.concurrency.enabled: false, or raise services.<svc>.concurrency.max_queue (and max_inflight with a root factory).
* **cmdsurface:** a command annotated kit/permissions is now refused on served surfaces (403 insufficient_scope) unless the caller's verified credential carries every listed scope; previously the default PermitAll ran it. Migrate by returning the scopes from the verifier (api.Claims.Scopes, a claims map scopes entry, socket.Identity.Scopes), or drop the annotation from commands that should stay open. A cli.WithPermission gate that re-implemented the check can be removed; it now runs after the built-in check and can only narrow.
* **cli:** serve exits 2 on services.socket.timeouts.{read_header,read,write,idle}, services.socket.auth.mode: mtls, and services.<svc>.cache for any svc but api, all previously accepted and ignored. Migration: delete those keys, or move shared values under services.all.
* **cmdsurface:** a served call repeating an Idempotency-Key its caller already completed now answers with the recorded result instead of running again, and a key reused for a different command or flags is refused 422 idempotency_key_reused. Send a fresh key per logical operation, or set services.<svc>.idempotency.enabled: false to run every call.
* **api:** the 401 body code changes from "unauthorized" to "unauthenticated" for api.Auth (every api, mcp HTTP and projection route), webhook signature refusals, and the kit serve engine protocol. Clients branching on "unauthorized" must match "unauthenticated" (or the 401 status).
* **transport:** a leaf declaring kit/auth-required no longer runs on a bare Authorization header, a claimed meta.caller, or a loopback api listener without Auth. Migrate: set APIConfig.Auth / rpcserve.Config.Auth / mcpserve.Config.Auth; bare mounts pass WithRESTAuth, WithSSEAuth, WithWSAuth, WithBusAuth, an api.Auth on the router (MountMCP), WithRPCAuthenticated or an established WithRPCCallMeta (MountRPC), WithCallMeta/WithAuthenticated (mcpsdk); Lambda API Gateway mappings need a gateway authorizer.
* **cli:** the rpc and mcp listeners now check Host and Origin like the api service. A proxy that forwards another Host to a loopback bind needs services.<svc>.host_check.allow; a cross-origin browser client needs services.<svc>.origin_check.allow. HTTP-plane blocks (security_headers, health, host_check, origin_check, body_limit, compression, metrics.scrape) set under services.socket are refused at exit 2: remove them or move them under services.all.
* **cli:** a kit-shipped service listening beyond loopback, and any service built from cli.ServeBridgeOptions, now refuses a caller over its per-tier rate with 429 rate_limited (ResourceExhausted, RATE_LIMITED). To keep the previous unlimited behavior set services.all.rate_limit.enabled: false, or raise services.<svc>.rate_limit.<tier>.per_minute and burst; a loopback service calls cli.ServeBridgeOptionsFor(r, svc, true).
* **serve:** tls, tls.acme, auth and auth.mtls are registered middleware blocks under every services.<svc> and services.all; an unknown key inside them, an adopter service's own included, is refused at exit 2. Migration: move such keys out of the tls and auth blocks.
* **cli:** serve refuses at exit 2 anything under services.all other than a registered middleware block (lifecycle keys, addr, path, insecure opt-ins, unknown blocks), and an unknown key inside a registered block of any service, not only api. Migration: move service-owned keys from services.all to services.<name>; fix or drop misspelled block keys.
* **cli:** with APIConfig.Auth set, the OpenAPI document, /docs, /schemas, huma operations registered through APIConfig.Resources, and unmatched paths answer 401 without credentials (previously 200 or 404). An oversized body to an unmatched path is 413, not 404. To keep the spec public, return (nil, nil) from the AuthFunc for GET /openapi.json (and /docs, /schemas/ if wanted); every other route still requires a credential.
* **cli:** the api service now answers 403 host_rejected to a Host its listener does not answer for (a loopback bind accepts localhost, 127.0.0.1, [::1]; a named or IP bind accepts that host; a wildcard bind checks nothing by default) and 403 origin_rejected to a POST/PUT/PATCH/DELETE from another browser origin. Opt out or widen with services.api.host_check.allow / .enabled: false and services.api.origin_check.allow / .enabled: false.
* **cmdsurface:** cli.ServeBridgeOptions(r) and cli.ValidateServeBridge(r) are now ServeBridgeOptions(r, svc) and ValidateServeBridge(r, svc); pass the service's registered name.
* **transport:** REST, projection (MountProjection included), MountMCP, MountRPC and RPCResource bodies over 1 MiB were accepted and are now refused (413 or ResourceExhausted); mcpsdk drops from the SDK's 4 MiB to 1 MiB. Raise per entry point with the new options or services.<svc>.body_limit.max_bytes; a negative Go option or body_limit.enabled: false removes the cap.
* **templates:** `kit init --update` moves a scaffolded project's mise.toml pins: go 1.26 -> 1.26.1 (exact), pnpm 9 -> 11, uv 0.5 -> 0.12, golangci-lint 2.12 -> 2.11.4, ruff 0.8 -> 0.15.11, lychee 0.18 -> 0.24.2, npm:release-please 16 -> 17; new pins buf 1.73.0 and npm:markdownlint-cli2 0.23.3. Migration: run `kit init --update`, then `mise install`, then re-run the project's lint and lockfile checks under the new tools; lychee 0.24 rejects a `[config]` table and a boolean `verbose` in lychee.toml (use top-level keys and a level string such as "info").
* **init:** kit init --update rewrites docker-compose service volumes from named volumes to ./.data/<service> bind mounts. Existing dev data stays in the old named volume; copy it over before restarting (e.g. docker run --rm -v <project>_pgdata:/from -v $PWD/.data/postgres:/to alpine cp -a /from/. /to/) or keep the old volume by editing the generated compose file.
* **mcpsdk:** a 2026-07-28 client (SDK clients probe server/discover first) is now served per request without a session instead of being downgraded to a 2025-11-25 session. Handlers registered via WithServerConfigurator that issue server-to-client requests (sampling, roots, session elicitation) get no channel for such a client; return InputRequests (multi round-trip) instead, as over stdio. For session-only serving, wrap Surface.Server() in mcp.NewStreamableHTTPHandler directly.
* **cli:** a socket service with a non-empty SocketConfig.Expose now refuses (NOT_ENABLED) every command outside those patterns, as documented; before, Expose was ignored and the whole tree was reachable. Add the patterns the socket must reach to Expose, or leave it empty for the whole tree.
* **cmdsurface:** a PermissionFunc refusal on MountWebhooks, MountOAuth or a Lambda API Gateway handler now answers 403 permission_denied (was 500 internal_error), and a binding to an interactive or self-hosting leaf answers 500 not_invocable (was 500 internal_error). Bus error envelopes carry code permission_denied / not_invocable where they carried internal.
* **cmdsurface:** MountREST answers a PermissionFunc refusal with 403 permission_denied and a call to an interactive or self-hosting leaf with 404 not_invocable, where both answered 500 internal_error. Clients that retried or alerted on those 500s should switch on the code instead.
* **cmdsurface:** served argv gains "--" before positional args. Commands reading cmd.ArgsLenAtDash() see 0, and a subprocess's os.Args carries the "--", for every served invocation with args. SubprocessRunner argv form is now <bin> <path...> [--flag=v...] [-- args...]; callers driving a non-kit binary with options in Args move them into Path or Flags. InvokeArgs single-dash tokens ("-v") are positional, no longer cobra shorthand flags; use the long form. Commands that parse their own argv (DisableFlagParsing) unaffected.
* **cmdsurface:** streaming calls over MountSSE, MountWS, RPC InvokeStream and StreamArgs now pass the permission and invocability gates. A call the PermissionFunc refuses, or one to an interactive or self-hosting leaf, is refused instead of streamed: SSE 403 permission_denied / 404 not_invocable, WS error frame permission_denied / not_invocable, RPC PermissionDenied / NotFound, StreamArgs ErrPermissionDenied / ErrNotInvocable. RPC Invoke and InvokeStream answer PermissionDenied / NotFound where they answered Internal. Remote streams are now audited once per refusal or run.
* **cmdsurface:** application/proto on /cmdsurface.v1.Commands/* now means binary protobuf; JSON callers send application/json. Result.data numbers that do not survive a double round trip arrive as strings (exact digits also in data_json). Events and results gain typed fields (result, data_json).
* **cmdsurface:** the socket service no longer invokes as `rpc`. A `SocketConfig.Policy` whose `AllowDestructiveOn` names `SurfaceRPC` no longer permits destructive commands over the socket; name `cmdsurface.SurfaceSocket` instead. Audit records, sink surface filters, and refusal messages for socket calls carry `socket`; update any `surfaces: [rpc]` sink filter meant for the socket.

### Features

* **api:** /healthz and /readyz on the api service ([f1e6247](https://github.com/hop-top/poly-kit/commit/f1e6247fcf84016c71cfec7a70e5ab47292f2692))
* **api:** add `HostCheck`, `OriginCheck` and `SecurityHeaders` middleware ([0bef225](https://github.com/hop-top/poly-kit/commit/0bef225d418d776fc30e92071fbc40c23245a3b1))
* **api:** body limit refusal in the listener's protocol ([52f52e4](https://github.com/hop-top/poly-kit/commit/52f52e47457b3da58453a19f20a691d90d340ea6))
* **api:** declare result cache revalidation in OpenAPI specs ([8d66c90](https://github.com/hop-top/poly-kit/commit/8d66c90c7459f2b4ec2a7a3f1c954f5f6f8ece91))
* **api:** ETag, 304 and Cache-Control on cached projected reads ([04fd10b](https://github.com/hop-top/poly-kit/commit/04fd10b8c885148cc09d549b5431e562f027c3f4))
* **api:** gzip/zstd response compression middleware ([e815f94](https://github.com/hop-top/poly-kit/commit/e815f94897d56fc758d0e6eb51503d05099cebb5))
* **api:** mark declared vs guessed side-effect in discovery and OpenAPI ([747c20b](https://github.com/hop-top/poly-kit/commit/747c20b703b350598ba4bf3c024033052d04c0dd))
* **api:** record HTTP-plane refusals for metrics ([c6c1038](https://github.com/hop-top/poly-kit/commit/c6c10385d347a51bf91fbdf23801b45efd2ed62a))
* **api:** resolve the client address behind trusted proxies ([9957b09](https://github.com/hop-top/poly-kit/commit/9957b091666ec88e84c75c2c9dd44d26f973dc24))
* **api:** router-wide middleware via WithOuterMiddleware ([cde1a1e](https://github.com/hop-top/poly-kit/commit/cde1a1ee2a085da4fbf91b44b1955678af801818))
* **api:** stream projected commands over SSE ([4f03760](https://github.com/hop-top/poly-kit/commit/4f03760fb4a142d16db27018a57c83454429fa08))
* **cli/policy:** carry a permissions: block in the policy file ([146c700](https://github.com/hop-top/poly-kit/commit/146c70096ef033019a92d94cfe87f675cd323f3c))
* **cli:** API keys with scopes, tenant, expiry and revocation ([ac37879](https://github.com/hop-top/poly-kit/commit/ac37879dc2e1180e081ba71cf07280653894d651))
* **cli:** audit chains from services.&lt;svc&gt;.audit.sinks and audit verify ([72fa80a](https://github.com/hop-top/poly-kit/commit/72fa80a7c0adcff63334465ee9bb19d2207390fe))
* **cli:** built-in mcp service over streamable HTTP ([46fa1bd](https://github.com/hop-top/poly-kit/commit/46fa1bda3435c0b61a9c552f56e48bee475aa37c))
* **cli:** check Host and Origin, set security headers on the api service ([2944f56](https://github.com/hop-top/poly-kit/commit/2944f5672edb11ca4b937afd620f3bbad5453b33))
* **cli:** compression block for the api service ([fb47c67](https://github.com/hop-top/poly-kit/commit/fb47c6738da1657c674b95abdc6a4bc255e17114))
* **cli:** concurrency block, on by default for every service ([3b6fd62](https://github.com/hop-top/poly-kit/commit/3b6fd62c24aa684dae60c6e0faa32480ff2a5fcb))
* **cli:** evaluate --policy permissions: rules in the served permission gate ([5bab095](https://github.com/hop-top/poly-kit/commit/5bab0954c0b4237d59e32ae2a306904bdc366be6))
* **cli:** HTTP-plane middleware on the mcp and rpc listeners ([dc173fd](https://github.com/hop-top/poly-kit/commit/dc173fda6f06066ac0d0aa0dac0248a0c8c6ea91))
* **cli:** point side-effect validation failures at spec coverage ([55e376f](https://github.com/hop-top/poly-kit/commit/55e376f5599a3b3e268a75e9be0dc0509f14299b))
* **cli:** rate_limit block, on by default beyond loopback ([fa82a71](https://github.com/hop-top/poly-kit/commit/fa82a7161984348d5ec8d1c9a8c39a95f596d4b8))
* **cli:** serve the mcp service over stdio ([3319c74](https://github.com/hop-top/poly-kit/commit/3319c7479738e7180cdf62681381b5372eccd197))
* **cli:** services.&lt;svc&gt;.trusted_proxies on every kit HTTP listener ([4648c17](https://github.com/hop-top/poly-kit/commit/4648c17be122d94caf315e663e46b1b8042d93df))
* **cli:** services.api.cache block and kit/cache-ttl validation ([ab71b54](https://github.com/hop-top/poly-kit/commit/ab71b546ec9ff82799fd0c0409234d560471a8ec))
* **cli:** services.socket.auth.mode peer ([2da67c4](https://github.com/hop-top/poly-kit/commit/2da67c46929e5ac87a0d75e0cb095ccda9461536))
* **cli:** shared resolver for services middleware config ([f3b5f6c](https://github.com/hop-top/poly-kit/commit/f3b5f6c82139f728674a452117390bb646911c3e))
* **cli:** stream served commands on the api service ([9bc8457](https://github.com/hop-top/poly-kit/commit/9bc84571286ba73c3a909b1f6470955394659540))
* **cli:** token create signs, token verify checks ([b3593f3](https://github.com/hop-top/poly-kit/commit/b3593f35b8286f7c955c63d0842860d297ea3f36))
* **cli:** WithServeRateLimit code defaults for rate_limit ([a6389b6](https://github.com/hop-top/poly-kit/commit/a6389b68e78d813060eed7bd9acb3884f2bf7aeb))
* **cli:** WithTokenCheck revocation hook for config-chosen verifiers ([588ed0a](https://github.com/hop-top/poly-kit/commit/588ed0a427ccc930f7d64b39dae7c8710a802b72))
* **cmdreflect:** reflect undeclared positional args; carry args in toolspec ([7a139e5](https://github.com/hop-top/poly-kit/commit/7a139e5823ea3d4c0ad1ecb14976eba1615e8c53))
* **cmdsurface:** admit invocation before streaming it ([893ebce](https://github.com/hop-top/poly-kit/commit/893ebcecad92b4983bba081ef583a1aaa1702299))
* **cmdsurface:** bridge-level command projection mount ([2204cf4](https://github.com/hop-top/poly-kit/commit/2204cf4a57adfa0a8e71509466eda7b577ce651d))
* **cmdsurface:** capacity gate on the invocation plane ([3d0c960](https://github.com/hop-top/poly-kit/commit/3d0c9601e96e5126b97fb840cab586972cabbfce))
* **cmdsurface:** ChainSink appends audits to a tamper-evident log ([3c0a1ed](https://github.com/hop-top/poly-kit/commit/3c0a1ed85db389adc5731d021377ca43b1ae612d))
* **cmdsurface:** Cloud Run projection switch and mount seam ([2348053](https://github.com/hop-top/poly-kit/commit/2348053c08b5c764d40a5fa57d7e8dbf55018aa0))
* **cmdsurface:** configurable audit field scan limit ([09f5694](https://github.com/hop-top/poly-kit/commit/09f56941b219b03a8226bd14174061fdb2e65a19))
* **cmdsurface:** deprecate `MountREST` and `MountMCP` ([f804e14](https://github.com/hop-top/poly-kit/commit/f804e14372463fb6ad89e35b2751e289cfe86307))
* **cmdsurface:** enforce kit/permissions scopes in the permission gate ([dab3b29](https://github.com/hop-top/poly-kit/commit/dab3b2909a45452e8b29296a4e2e81a30fb99652))
* **cmdsurface:** MountRPC call-meta, auth and handler options ([25cbaa4](https://github.com/hop-top/poly-kit/commit/25cbaa415045abd97d13a9f3f8efdd994b7805ab))
* **cmdsurface:** MountRPC on generated cmdsurface.v1.Commands handler ([59f6622](https://github.com/hop-top/poly-kit/commit/59f6622214d70794dcb43651be25a22b6ceafa61))
* **cmdsurface:** opt-in RPC response compression ([f1bd23b](https://github.com/hop-top/poly-kit/commit/f1bd23bc068dc44d2917fc72fb1522153b6dd996))
* **cmdsurface:** publish cmdsurface.v1.Commands proto + Go stubs ([bc1cb7b](https://github.com/hop-top/poly-kit/commit/bc1cb7b896fab4c1156a5488ba39a1211aeaf8f3))
* **cmdsurface:** rate-limit gate on the invocation plane ([f1193c5](https://github.com/hop-top/poly-kit/commit/f1193c53b41ef01a180f93a406b832f3cee21fe6))
* **cmdsurface:** read-tier result cache at invocation slot 8 ([bf8969a](https://github.com/hop-top/poly-kit/commit/bf8969ae9094e643f55f319f1fc62be46c2560b5))
* **cmdsurface:** replay Idempotency-Key on the served path ([8f5fbe8](https://github.com/hop-top/poly-kit/commit/8f5fbe8d3c5bd6fcc4bf5dd9b56349622d7be3ba))
* **cmdsurface:** show the permission gate the invocation and verified scopes ([381d4ba](https://github.com/hop-top/poly-kit/commit/381d4bac93acd2c0016b917934f68d955d0d99eb))
* **cmdsurface:** translate the declarative sinks: block ([1aece8a](https://github.com/hop-top/poly-kit/commit/1aece8aa0deec0ff21bf5e2474521ecf1f6c1a24))
* **cmdsurface:** translate webhook, bus and cron config blocks into mount inputs ([4119ba6](https://github.com/hop-top/poly-kit/commit/4119ba6c4f255df254f55c6e5bb1ae0b4ac37978))
* **examples:** long-running item watch in served fixture ([0f92f64](https://github.com/hop-top/poly-kit/commit/0f92f64001ebc052501381c263cddcc7b8f63971))
* **kv:** in-memory driver with expiry and LRU eviction ([30df34b](https://github.com/hop-top/poly-kit/commit/30df34b96bfcf2f80bc1ba91d11c4a1707b3261d))
* **mcp:** pass declared positional args as an args array ([f7c9707](https://github.com/hop-top/poly-kit/commit/f7c97072ac72d1cea24472aef9b5dea480469ff6))
* **mcpsdk:** 403 insufficient_scope step-up challenge over HTTP ([e8cb81d](https://github.com/hop-top/poly-kit/commit/e8cb81d26d7469e5149b0cafeb17d1b5663f152e))
* **mcpsdk:** add `WithOriginAllowlist` Origin validation ([c614d70](https://github.com/hop-top/poly-kit/commit/c614d7065c8c88d1fdd6c5714f8b9266c27c99d9))
* **mcpsdk:** export JSON-RPC refusal writer, opt out of SDK rebinding check ([659b7ca](https://github.com/hop-top/poly-kit/commit/659b7ca47880f0ddd4cae220ddd6c7ef26575ff6))
* **mcpsdk:** host-supplied call meta, auth verdict, elicited confirmation ([d9f3785](https://github.com/hop-top/poly-kit/commit/d9f3785d724bd1a9e1e7aed9d50030c14a399d81))
* **mcpsdk:** serve 2026-07-28 statelessly beside sessions on one endpoint ([c99bf85](https://github.com/hop-top/poly-kit/commit/c99bf8501784d533457d5e8cf8be609abe3ecff2))
* **mcpserve:** answer 2026-07-28 over HTTP beside sessions ([9ce0003](https://github.com/hop-top/poly-kit/commit/9ce0003d3f404dcf7835499a7b0a47eb1b8f514d))
* **observability:** OpenTelemetry spans and metrics for served commands ([3d1366c](https://github.com/hop-top/poly-kit/commit/3d1366cb9dab05a5dc6497f0bf8e077cf900443a))
* **observability:** Prometheus scrape endpoint at HTTP slot 7 ([d9d7bae](https://github.com/hop-top/poly-kit/commit/d9d7bae642c56369828c268f32bc9e89842961d8))
* **policy:** per-caller delegation policy, persisted budgets, per-caller discovery ([9a88e4e](https://github.com/hop-top/poly-kit/commit/9a88e4e64ff0569bf2bac576988d4c718a793b66))
* **rpc:** Authenticate interceptor for unary and streaming calls ([df0af01](https://github.com/hop-top/poly-kit/commit/df0af01253a84bc939501099f030bf369c64df37))
* **rpc:** serve h2c alongside HTTP/1.1 in ListenAndServe ([2c9fa88](https://github.com/hop-top/poly-kit/commit/2c9fa88de9dca5cd27055b246b1438d413da1206))
* **rpcserve:** adopter interceptors inside kit's gates ([495f3a4](https://github.com/hop-top/poly-kit/commit/495f3a4496f872c6e9aac5d3f9067717bd826985))
* **rpcserve:** built-in rpc service on the transport seam ([31d0312](https://github.com/hop-top/poly-kit/commit/31d0312ccd224352d8d1fc44d2a0ba7908ef1a43))
* **rpcserve:** serve RFC 9728 protected resource metadata ([809bd86](https://github.com/hop-top/poly-kit/commit/809bd86df93ff1799b81703fdc0af1797209be63))
* **security:** hash-chained audit log with verifier ([726c1f1](https://github.com/hop-top/poly-kit/commit/726c1f11fa141fc4c613b92855c0b77b7fe2fa2e))
* **serve:** check client certificates against auth.mtls.crl_file ([6fcf30a](https://github.com/hop-top/poly-kit/commit/6fcf30aea7b8066b86bd59ce9bc3a2a6573340c0))
* **serve:** configurable server timeouts and per-command deadlines ([cf8ff3b](https://github.com/hop-top/poly-kit/commit/cf8ff3b4851d96436f35ae1c8b95ba9a3d1de4c7))
* **serve:** cors block at HTTP slot 9 ([c031de0](https://github.com/hop-top/poly-kit/commit/c031de07ff413be79c1af9ccc154a02638dbc717))
* **serve:** expose supervisor run record to services as RunView ([35957ad](https://github.com/hop-top/poly-kit/commit/35957adc826926212af648d3eb8bdfcbdb002e99))
* **serve:** log and count failed TLS handshakes ([d675247](https://github.com/hop-top/poly-kit/commit/d6752473298ebcc7c9250058b5068c8ea11a8ec8))
* **serve:** persisted per-caller quotas over time windows ([de057dc](https://github.com/hop-top/poly-kit/commit/de057dc56c8185ff118c92eee3c09bd36619f583))
* **serve:** reload TLS certificate and CA files on change ([1f38762](https://github.com/hop-top/poly-kit/commit/1f38762fb81eb9e9a50ec90004c23b4845d2fe83))
* **serve:** ship kit-default policy, the remote default without --policy ([c6a0b24](https://github.com/hop-top/poly-kit/commit/c6a0b240df133a6b3c22024ea4f5a90956d137e2))
* **serve:** TLS and mTLS client-certificate auth on api, rpc and mcp listeners ([dc36ba1](https://github.com/hop-top/poly-kit/commit/dc36ba1aa384ed05a9d9f8a2371065d7901c5705))
* **socket:** peer-credential authenticator ([7390af2](https://github.com/hop-top/poly-kit/commit/7390af23308f8a9f896d5f9b54f4fb684e737cd6))
* **socket:** scope source for peer-authenticated callers ([f02511f](https://github.com/hop-top/poly-kit/commit/f02511f1a0d1d640dcbc9aaf75aff8f40caa5ea6))
* **templates:** cli-go scaffold sets served middleware defaults ([52cf3ab](https://github.com/hop-top/poly-kit/commit/52cf3ab865c938c040d30f64a7dc5f31d3634089))
* **templates:** mount spec and spec coverage in cli-go root ([e3e8f89](https://github.com/hop-top/poly-kit/commit/e3e8f89f995cac0d2ddb97c6a08f537ea963b0b9))
* **templates:** register the mcp service in the cli-go scaffold ([41d5986](https://github.com/hop-top/poly-kit/commit/41d59861885f2b43e191eb17f6a92c075dccfcd6))
* **templates:** register the rpc service in the cli-go scaffold ([bb59737](https://github.com/hop-top/poly-kit/commit/bb5973793f829816fd64302282db7e8a59796828))
* **toolspec:** negotiate &lt;tool&gt; spec schema version from KIT_TOOLSPEC_SCHEMA ([e1bdd60](https://github.com/hop-top/poly-kit/commit/e1bdd60dd7146cdca06fb077fdd1b60a34054136))
* **transport:** built-in bearer verifiers: jwt, jwks, oidc ([32638da](https://github.com/hop-top/poly-kit/commit/32638da9951835f8e29a4dd781132c7aa08d864f))
* **transport:** cap request bodies on every HTTP entry point ([7170c70](https://github.com/hop-top/poly-kit/commit/7170c701dd6e2acb454ffdce7a64836e8a89b991))
* **transport:** carry W3C trace context to runners and child processes ([2d0176f](https://github.com/hop-top/poly-kit/commit/2d0176f2a93cf124bc4a35d97255b1c16b3153ff))
* **transport:** MCP authorization flow at the HTTP edge ([48dd9af](https://github.com/hop-top/poly-kit/commit/48dd9af275ce76797fda44aed4fef275e384a476))


### Bug Fixes

* **api:** api.Auth refuses as unauthenticated with a challenge, counted ([495bd55](https://github.com/hop-top/poly-kit/commit/495bd55790992ce88a5660a97a7e6afe01e13dfe))
* **api:** CORS follows the Fetch standard ([a9e0511](https://github.com/hop-top/poly-kit/commit/a9e0511470596d396f4362ea9a469c5d0fa4e1e3))
* **api:** name protected resource metadata in REST 403 insufficient_scope ([e9bee6c](https://github.com/hop-top/poly-kit/commit/e9bee6c94078e14185aea7bdd06a947123b526d7))
* **api:** pass flush and deadline control through logger writer ([cc9abb9](https://github.com/hop-top/poly-kit/commit/cc9abb95e0d56eabb2070394b2e497d3e499ff0e))
* **changelog:** keep commit and PR links on rewritten bullets ([af5ed1e](https://github.com/hop-top/poly-kit/commit/af5ed1efe198b42894b220972a5522a9ec104c7f))
* **cli:** body limit, compression and auth cover every api route ([5e407be](https://github.com/hop-top/poly-kit/commit/5e407bed3afd4a4e2f0b0b4b60ae79d92fcb2185))
* **cli:** charge max_ops budget only once slot 6 admits ([9434450](https://github.com/hop-top/poly-kit/commit/94344505e1ec4b035008035211cfe74d3c8b468c))
* **cli:** close the result-cache store when api start fails ([7612ff5](https://github.com/hop-top/poly-kit/commit/7612ff59dfe4ecaa6923ff06a5e9c018c05a5c58))
* **cli:** create API key store owner-only ([c3bc850](https://github.com/hop-top/poly-kit/commit/c3bc850a121f6c5aa976d22cb450bbe8d88392be))
* **cli:** idempotency capture no longer pins the leaf's writer ([c1a87d1](https://github.com/hop-top/poly-kit/commit/c1a87d1bb73e5fb15750749735ee3500ff03b9ca))
* **cli:** metrics scrape endpoint behind the Host and Origin checks ([373a46e](https://github.com/hop-top/poly-kit/commit/373a46e6d8d0611e6ba2a5c427ac5bafb51654c2))
* **cli:** name the missing jwks url or oidc issuer before the audience ([89fea12](https://github.com/hop-top/poly-kit/commit/89fea12bb21a5aae0a15ea389f5edd2d91b930fa))
* **cli:** narrow the socket service to SocketConfig.Expose ([cd521b8](https://github.com/hop-top/poly-kit/commit/cd521b83575b1c819fe8dbce08651d495aa6ad62))
* **cli:** quota and caller policy name a transport-vouched caller by nothing it claims ([b322dc0](https://github.com/hop-top/poly-kit/commit/b322dc03f1ab4d47489c51500d79ca7129bd08d5))
* **cli:** refuse bearer auth modes under services.socket ([8d08a68](https://github.com/hop-top/poly-kit/commit/8d08a68a85603abee4833931ba73798ed4adefea))
* **cli:** refuse settings no service applies ([e379352](https://github.com/hop-top/poly-kit/commit/e37935280ddb39094896956f1309c63dca904eb4))
* **cli:** refuse tls, tls.acme and auth.mtls under services.socket ([c578392](https://github.com/hop-top/poly-kit/commit/c578392243f38ddb35e308c221200a62a1059e1b))
* **cli:** report empty kit/side-effect as missing in Root.Validate ([2d26586](https://github.com/hop-top/poly-kit/commit/2d265869690c9af49d34ee341ee2908de06e56b9))
* **cli:** scope served --idempotency-key replay to the caller ([b5ed2fc](https://github.com/hop-top/poly-kit/commit/b5ed2fc16610604ec9b45d0cf1a43ca53dcf0df2))
* **cli:** served idempotency store purges past the longest service ttl ([6e19a47](https://github.com/hop-top/poly-kit/commit/6e19a47b85505e49cc3d27094ef48cca5ba86b8b))
* **cli:** services.* keys from env, -c and config files reach serve ([37334b6](https://github.com/hop-top/poly-kit/commit/37334b6509b5b1c92e6e7bc3c3c7553a42504b91))
* **cli:** stop pre-parse flag scans at "--" ([917a833](https://github.com/hop-top/poly-kit/commit/917a833d3d3f5d758a87810e30c5ffb824139a04))
* **cli:** tell a malformed kit/side-effect tag from a missing one on --dry-run ([deef800](https://github.com/hop-top/poly-kit/commit/deef8007b291cbb0c697876fa1e69eb9d213f42c))
* **cli:** warn on runnable command groups without a side-effect tier ([247aeff](https://github.com/hop-top/poly-kit/commit/247aeffc127817f14a3eb4ac527f5b3e7377ed9c))
* **cmdsurface:** add `SurfaceSocket`; socket service stops pinning rpc ([072228a](https://github.com/hop-top/poly-kit/commit/072228acc9c2135d0d7964682f3fd9d49fe045bc))
* **cmdsurface:** admit streamed invocations through the bridge gates ([05e546c](https://github.com/hop-top/poly-kit/commit/05e546c21318eff67045bdb8b73abcb7724c2dfc))
* **cmdsurface:** an idempotency replay takes no capacity slot ([0091412](https://github.com/hop-top/poly-kit/commit/009141288e8b7c16d5617871353f948ee3a55eaa))
* **cmdsurface:** end options before served positional args ([26e7994](https://github.com/hop-top/poly-kit/commit/26e79940d7b6ef9b5f3a465043e7be031fed7438))
* **cmdsurface:** idempotency scope follows the established identity ([62d71e7](https://github.com/hop-top/poly-kit/commit/62d71e762c5cba376c86a43b6d3ef14afbee003a))
* **cmdsurface:** label the D2 initialize wire fixture legacy ([cdf6a51](https://github.com/hop-top/poly-kit/commit/cdf6a517202363e36c1a65e454e1698be0418748))
* **cmdsurface:** map permission and invocability refusals on MountREST ([b5b0bfe](https://github.com/hop-top/poly-kit/commit/b5b0bfe69a34f8d790164b9f5cb4da4dbdac3050))
* **cmdsurface:** MountMCP carries the idempotency key and marks replays ([fe22e34](https://github.com/hop-top/poly-kit/commit/fe22e3474684ca45e4c32f7df73f1aaba373018c))
* **cmdsurface:** name permission and invocability refusals on passthrough surfaces ([9bb0d20](https://github.com/hop-top/poly-kit/commit/9bb0d20ac27d28d4513f5dd71a5966f132fdf797))
* **cmdsurface:** one idempotency scope; transport-vouched callers are the owner ([fa54ef2](https://github.com/hop-top/poly-kit/commit/fa54ef2131d9a958554461c7226314847260b647))
* **cmdsurface:** per-command deadline bounds a result-cache miss ([fc7ea26](https://github.com/hop-top/poly-kit/commit/fc7ea2604f2bed56dab42236b71b5c4cf9206215))
* **cmdsurface:** rate-limit and result-cache keys trust only an established identity ([82c429d](https://github.com/hop-top/poly-kit/commit/82c429d627e36992c7e382d57493a1b4c912a69e))
* **cmdsurface:** redact audit records before sink fan-out ([12b2b17](https://github.com/hop-top/poly-kit/commit/12b2b170539f4cbed1aa41e44accc5a0f80248f9))
* **cmdsurface:** Retry-After on Lambda API Gateway 429 ([2296ec9](https://github.com/hop-top/poly-kit/commit/2296ec98413be3b51a84c99f238ba64542bd8e47))
* **cmdsurface:** scope result-cache key as idempotency scopes it ([5b45f4b](https://github.com/hop-top/poly-kit/commit/5b45f4b08e7244b7d1cd9bd22545b420332ed052))
* **examples:** make spaced lychee.toml loadable by lychee 0.24 ([04113ed](https://github.com/hop-top/poly-kit/commit/04113ed4c81f484e9110b727b31c517d849dc7cf))
* **examples:** spaced ts .nvmrc on node 22 ([67a38f3](https://github.com/hop-top/poly-kit/commit/67a38f377b9387b80e10d7281298ca5846b76087))
* **idemstore:** purge expired sqlite rows on open and periodically ([9943a67](https://github.com/hop-top/poly-kit/commit/9943a6778962388b8a38ab28f2dfe9062145c0c8))
* **init:** resync kit init managed assets with templates/shared ([24f77d1](https://github.com/hop-top/poly-kit/commit/24f77d14da38363c22619f83440c88c1399628a4))
* **mcp:** answer stdio requests read before end of input ([398f93f](https://github.com/hop-top/poly-kit/commit/398f93f590312175e669523fccf6f2169a375697))
* **mcpsdk:** a task-augmented call carries no idempotency key ([8817461](https://github.com/hop-top/poly-kit/commit/8817461c10c277b80f9978fc6bc87e5ea8dcf188))
* **mcpsdk:** admit a task once and run that admission ([91394e2](https://github.com/hop-top/poly-kit/commit/91394e2936318f1791d6018650becc062efc2ea9))
* **mcpsdk:** ask for confirmation only after the machine gates ([ce7c37b](https://github.com/hop-top/poly-kit/commit/ce7c37bc06d2104c5c3647a42b4c998fafdfdcdb))
* **mcpsdk:** run progress-streamed calls through the bridge gates ([c340c97](https://github.com/hop-top/poly-kit/commit/c340c97a616f9396d91f3f410ca0fb0e00b1e793))
* **mcpserve:** end a stalled request body read on stop ([d216052](https://github.com/hop-top/poly-kit/commit/d216052e8fc4e113c448714555599d95b9a09534))
* **mcpserve:** withhold management-only commands from the tool list ([711c7ef](https://github.com/hop-top/poly-kit/commit/711c7eff8a77e85df449c9f1da994aa77ffbd6b8))
* **observability:** record the resolved client address on HTTP spans ([e562643](https://github.com/hop-top/poly-kit/commit/e562643a1be051c5fd2b473f510db042fc426824))
* **observability:** second-scale buckets for the request duration histogram ([805520e](https://github.com/hop-top/poly-kit/commit/805520e3b969f0af599ea709d05d276f0b07b548))
* **rpc:** map ResourceExhausted to 429 and rate_limited with Retry-After ([9ebe849](https://github.com/hop-top/poly-kit/commit/9ebe84943cadc7e15d23cf1b0b7d3c2edd50ea17))
* **serve:** no-auth exposure refusal names auth.mode ([e4de35e](https://github.com/hop-top/poly-kit/commit/e4de35e3b7852e27b2ce9a11d6bcf330c45b8d99))
* **serve:** refusal before the body waits for a body still arriving ([1c0442d](https://github.com/hop-top/poly-kit/commit/1c0442dc15d44659306d718a1ba6c0314be9d1a2))
* **serve:** stalled clients no longer hold stop or refused connections ([409c53a](https://github.com/hop-top/poly-kit/commit/409c53a2604f24bb48dfa635f7c5527318e15d2a))
* **transport:** kit/auth-required admits only an established caller ([d9a85bd](https://github.com/hop-top/poly-kit/commit/d9a85bd882f2ab8f3273c7c6ee861d6da1e8bc4e))


### Performance

* **redact:** screen rules by literal and length before regex ([9b02352](https://github.com/hop-top/poly-kit/commit/9b02352437e7484695816ea5a304256559b5ac99))


### Build

* **templates:** pin scaffold tools to the versions kit's CI runs ([2464b2c](https://github.com/hop-top/poly-kit/commit/2464b2c24e210a7a43155c2bf7ff277e712a53b4))

Full diff: [kit/v0.5.0-alpha.15...kit/v0.5.0-alpha.16](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.15...kit/v0.5.0-alpha.16)

## [0.5.0-alpha.15](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.14...kit/v0.5.0-alpha.15) (2026-09-26)


### Features

* **cli:** compact GLOBAL FLAGS and --help-&lt;group&gt; row in Go help ([57dfe86](https://github.com/hop-top/poly-kit/commit/57dfe86aa19497e30a4feb8f9fa125aa93ebc9dd))


### Bug Fixes

* **cli:** keep --no-hints in default GLOBAL FLAGS ([45bcdc8](https://github.com/hop-top/poly-kit/commit/45bcdc867ba1e0545b4d9dffda10e2f2871faafd))
* **cli:** keep root GLOBAL FLAGS split on repeat Execute ([a796930](https://github.com/hop-top/poly-kit/commit/a796930f29d203650e487573a4510e4983871a17))
* **cli:** short --offline usage, matching TS/Python ([299e20a](https://github.com/hop-top/poly-kit/commit/299e20a8daa1951afc57ead6864f0d992dce5b29))

## [0.5.0-alpha.14](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.13...kit/v0.5.0-alpha.14) (2026-09-25)


### Bug Fixes

* **cli:** no command-group header without visible commands ([325e0db](https://github.com/hop-top/poly-kit/commit/325e0db4ea154598055cfe86533fbb3a6173ea74))
* **cli:** title root's ungrouped commands COMMANDS in cobra help ([bde77a9](https://github.com/hop-top/poly-kit/commit/bde77a927a87eb1ab6324b5883daa238c956794a))

## [0.5.0-alpha.13](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.12...kit/v0.5.0-alpha.13) (2026-09-25)


### ⚠ BREAKING CHANGES

* **toolspec:** manifest `side_effect` and `idempotent` carry `"unknown"` where they previously carried `""` for an unannotated command. Consumers matching on the empty string must accept both.

### Features

* **toolspec:** undeclared side-effect is unknown, not read ([2c53c89](https://github.com/hop-top/poly-kit/commit/2c53c897196db3fa0fc319d4c8f8b4c8417c4fc8))


### Bug Fixes

* **build:** pin Go toolchain and keep the push gate finishable ([b8d4e9a](https://github.com/hop-top/poly-kit/commit/b8d4e9a01c1b0ed8ad9f2c660d609e48e52ff838))
* **toolspec:** render MCP tools per leaf, matching live server ([be86dec](https://github.com/hop-top/poly-kit/commit/be86dec0ff58252f04ab444795bd398b89d9fcf5))

## [0.5.0-alpha.12](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.11...kit/v0.5.0-alpha.12) (2026-09-23)


### Bug Fixes

* **cli:** render status under tag-driven formats ([8a48e1d](https://github.com/hop-top/poly-kit/commit/8a48e1d6871d2a591c48bd352a68a1decfcc9151))

## [0.5.0-alpha.11](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.10...kit/v0.5.0-alpha.11) (2026-09-22)


### ⚠ BREAKING CHANGES

* **cli:** root --help moves persistent globals out of FLAGS into a GLOBAL FLAGS section for every downstream CLI. Scripts scraping the root FLAGS block need updating. HelpConfig.SplitGlobals no longer exists; drop the field from any Config literal setting it.

### Bug Fixes

* **cli:** split GLOBAL FLAGS on root help by default ([dcd2b88](https://github.com/hop-top/poly-kit/commit/dcd2b88d7926ad408c00fbbb9f64d834c98cf117))
* **cli:** strip GLOBAL FLAGS heading styling under --no-color ([15fd049](https://github.com/hop-top/poly-kit/commit/15fd0497f3e61dbfd6a788349779d5274a7819b1))

## [0.5.0-alpha.10](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.9...kit/v0.5.0-alpha.10) (2026-09-22)


### Features

* **cli:** opt-in GLOBAL FLAGS split on root help ([44fd503](https://github.com/hop-top/poly-kit/commit/44fd503f5a13a2346290d59021c734aa1d1e9b5b))

## [0.5.0-alpha.9](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.8...kit/v0.5.0-alpha.9) (2026-09-21)


### Features

* **routellm:** accept tier names in model field ([84db50a](https://github.com/hop-top/poly-kit/commit/84db50a9258883a86e67cefc52133d955ce797ae))

## [0.5.0-alpha.8](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.7...kit/v0.5.0-alpha.8) (2026-09-18)


### ⚠ BREAKING CHANGES

* **mcpsdk:** the tasks extension module path changes from mcpext.example/tasks to hop.top/mcp-tasks. The old path never resolved for consumers, so only in-repo importers are affected.

### Features

* **parity:** pin the exit-code taxonomy across all five ports ([#319](https://github.com/hop-top/poly-kit/issues/319)) ([dbe68c5](https://github.com/hop-top/poly-kit/commit/dbe68c5987738f62954597a8038e7b2929688005))


### Bug Fixes

* **ci:** detect promotions by value, not diff text ([649f634](https://github.com/hop-top/poly-kit/commit/649f6342da607171e9b46c6ff048292ed61f2bf3))
* **deps:** require mcp-tasks v0.1.0-alpha.1 ([e6bb95d](https://github.com/hop-top/poly-kit/commit/e6bb95dc186b35cd4d52709e77a8b34b9ff32e38))
* **mcpsdk:** rename tasks extension to hop.top/mcp-tasks ([9e0ecec](https://github.com/hop-top/poly-kit/commit/9e0ecec18c7ac2c294e2a418c498ff7bcd15e6a1))
* **sdk:** add CONSENT_REFUSED and PREREQUISITE to the four SDK ports ([#314](https://github.com/hop-top/poly-kit/issues/314)) ([c937bef](https://github.com/hop-top/poly-kit/commit/c937befdab1030f77bc13ee9f641430b44f43705))
* **transport:** map CONSENT_REFUSED and PREREQUISITE off 500 ([#318](https://github.com/hop-top/poly-kit/issues/318)) ([66a9c54](https://github.com/hop-top/poly-kit/commit/66a9c540ffde0c1d5a8207a6d26f750fe950f7e3))

## [0.5.0-alpha.7](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.6...kit/v0.5.0-alpha.7) (2026-09-12)


### Features

* **output:** add CONSENT_REFUSED code at exit 7 ([#307](https://github.com/hop-top/poly-kit/issues/307)) ([210f5ef](https://github.com/hop-top/poly-kit/commit/210f5eff0b1d5664f0c172b140991849a543bcfc))
* **output:** add PREREQUISITE code at exit 70 ([#310](https://github.com/hop-top/poly-kit/issues/310)) ([0aebeba](https://github.com/hop-top/poly-kit/commit/0aebebaadfeb2bccc842c9970ee77d2087f547c3))


### Bug Fixes

* **cli:** code policy load failure as USAGE, not UNAUTHORIZED ([#312](https://github.com/hop-top/poly-kit/issues/312)) ([fc9ea14](https://github.com/hop-top/poly-kit/commit/fc9ea14427d033e83ec461a7f4452a39abef69e2))
* **output:** classify scenario-grader codes in TransienceForCode ([#311](https://github.com/hop-top/poly-kit/issues/311)) ([d85e829](https://github.com/hop-top/poly-kit/commit/d85e829dd4a1aa4ff804031d0283b00b56fd5e61))

## [0.5.0-alpha.6](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.5...kit/v0.5.0-alpha.6) (2026-09-12)


### Bug Fixes

* **cli:** classify confirm refusals as transient ([#302](https://github.com/hop-top/poly-kit/issues/302)) ([5fd0872](https://github.com/hop-top/poly-kit/commit/5fd0872f86201a444f36712cba1b6e7fb5a30c1a))

## [0.5.0-alpha.5](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.4...kit/v0.5.0-alpha.5) (2026-09-11)


### Bug Fixes

* **hooks:** unblock pre-push on branch deletion ([7e4a795](https://github.com/hop-top/poly-kit/commit/7e4a795abb4ee0f43f3cc4f4c22ef004845edbc2))
* **output:** truncate overlong table cells instead of dropping columns ([9c5ed6a](https://github.com/hop-top/poly-kit/commit/9c5ed6a02d93c62c2e26e246c8bf3fca77506290))

## [0.5.0-alpha.4](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.3...kit/v0.5.0-alpha.4) (2026-09-08)


### ⚠ BREAKING CHANGES

* **console:** kit conformance harness record exit codes change; scripts branching on 3, 4 or 5 need updating.
* **conformance:** `hop.top/kit/go/console/cli/conformance/harness` and `.../verifynoleak/...` move to `hop.top/kit/go/conformance/harness` and `hop.top/kit/go/conformance/verifynoleak/...`. Adopters importing the harness toolkit update the import path; no API change. No forwarding aliases — kit ships breaking changes directly on the alpha channel.
* **cli:** the api service refuses to start on a non-loopback address when no delegation policy is configured. Name a `--policy`, listen on loopback, or set `services.api.insecure_no_policy: true` to restore the previous behaviour.
* **kv:** `kv.Open` requires importing the driver package for the chosen backend; sqlite and badger were previously linked in unconditionally.

### Features

* **bridge:** match payloads to manifest accept rules ([5fcabd3](https://github.com/hop-top/poly-kit/commit/5fcabd384b65c623a8f7e892ba7f2eeffe4560da))
* **bridge:** match payloads to manifest accept rules ([af57a67](https://github.com/hop-top/poly-kit/commit/af57a67736c501ed701c5395631e95bee804fb62))
* **cli:** opt-in flag autocorrect for read-only commands ([#291](https://github.com/hop-top/poly-kit/issues/291)) ([aae90c4](https://github.com/hop-top/poly-kit/commit/aae90c462444c78c3198c6ec4a43974e9905dc8e))
* **cli:** suggest corrections on flag parse errors ([#290](https://github.com/hop-top/poly-kit/issues/290)) ([05a93d9](https://github.com/hop-top/poly-kit/commit/05a93d908d48f85b4ebf4e54c77bf3c9c6c7af75))
* **engine:** optional If-Match precondition on document PUT ([#280](https://github.com/hop-top/poly-kit/issues/280)) ([4433446](https://github.com/hop-top/poly-kit/commit/443344686d0cbf548c414fad7c9bc45bd72085b6))
* **kv:** add context-carrying opener alongside Opener ([6998bac](https://github.com/hop-top/poly-kit/commit/6998bac9414809b9d9a0dcdcdb8a3d99c024387f))
* **sdk:** port the consenting-telemetry factor to the TS and Python compliance checkers ([#281](https://github.com/hop-top/poly-kit/issues/281)) ([6e205b8](https://github.com/hop-top/poly-kit/commit/6e205b889a365e2e3a648dff60f975d1d9dba0cd))


### Bug Fixes

* **cli:** deny remote serving without a delegation policy ([217f60e](https://github.com/hop-top/poly-kit/commit/217f60ef412c11e73e841749159835db648250d3))
* **cli:** keep the discarded dispatch off `fang`'s terminal-probing error handler ([#295](https://github.com/hop-top/poly-kit/issues/295)) ([d48c404](https://github.com/hop-top/poly-kit/commit/d48c40454f49be105e1101131f4cb3e3a0fab7fc))
* **cli:** read the confirm prompt from `/dev/tty`, not the command's stdin ([#292](https://github.com/hop-top/poly-kit/issues/292)) ([c9322b0](https://github.com/hop-top/poly-kit/commit/c9322b0bde8a11619e65d5583e60e80b76cefc28))
* **console:** resolve four doc-versus-source drifts ([#274](https://github.com/hop-top/poly-kit/issues/274)) ([a6582ff](https://github.com/hop-top/poly-kit/commit/a6582ffe1ac6467d69ce3a4c4c0a25ef892caf53))
* **contracts:** correct buf es out path, drop orphan ts stubs ([#275](https://github.com/hop-top/poly-kit/issues/275)) ([6a8c185](https://github.com/hop-top/poly-kit/commit/6a8c18545a1ad3c2732eb4eecae485e3b30288ec))
* **hooks:** resolve the pre-push base to the nearest upstream ([#293](https://github.com/hop-top/poly-kit/issues/293)) ([7ef032c](https://github.com/hop-top/poly-kit/commit/7ef032cd93e6693dc1889ba3f270aaa2815cf7ae))
* **kv:** guard the TiDB driver dial ([d1c5d11](https://github.com/hop-top/poly-kit/commit/d1c5d11bdfbdbedc1167d5f49a06bd39ee0af011))
* **kv:** police the initial connect in all four drivers ([74b4d98](https://github.com/hop-top/poly-kit/commit/74b4d98d5ef3ed67e5157268fb0060700aa738d0))
* **kv:** police the initial connect through a context-carrying opener ([5d59531](https://github.com/hop-top/poly-kit/commit/5d5953116d5dc31b1ed4bfc94c3b201b3c73ba71))
* **kv:** reach etcd and tidb through Open via driver registry ([3695db6](https://github.com/hop-top/poly-kit/commit/3695db625fbb72a6a5d17a240d104f9da139bbe9))
* **netpolicy:** enforce --offline beyond net/http ([19d73b4](https://github.com/hop-top/poly-kit/commit/19d73b4656e8ca73ca6623bcaac36de3e7293241))
* **netpolicy:** extend offline enforcement past net/http ([d9f55cf](https://github.com/hop-top/poly-kit/commit/d9f55cf50d09f444a1589140cb6896cbd0417f38))
* **notify:** route SMTP dial through the offline guard ([db2d94f](https://github.com/hop-top/poly-kit/commit/db2d94f32c3816bb747ff344a26082bd73575764))
* route kit's own egress call sites through the netpolicy guards ([b164f05](https://github.com/hop-top/poly-kit/commit/b164f05e807d248bf89aaae1edf427411a01010b))
* **secret:** register file and openbao backends ([138957c](https://github.com/hop-top/poly-kit/commit/138957cc43348fabe13b5197c99828a66bad1a99))
* **secret:** register file and openbao backends ([91e33cf](https://github.com/hop-top/poly-kit/commit/91e33cf94799f52d95d32dd4704cf8c55a07c403))
* **transport,bus:** guard WebSocket handshakes explicitly ([db635ba](https://github.com/hop-top/poly-kit/commit/db635ba233e74d24a189971462cf59a0113b8e4a))


### Performance

* **engine:** drop fsync in the store property tests' SQLite databases ([#288](https://github.com/hop-top/poly-kit/issues/288)) ([7a27205](https://github.com/hop-top/poly-kit/commit/7a27205f869d21ee609c09597e4d51e001f2c299))
* **engine:** parallelize and short-gate the store property tests ([#287](https://github.com/hop-top/poly-kit/issues/287)) ([08463ca](https://github.com/hop-top/poly-kit/commit/08463cacc1e5f8223592d359091cb8ece0d9403b))


### Refactored

* **conformance:** move adopter libraries out of the command tree ([4efdce2](https://github.com/hop-top/poly-kit/commit/4efdce25b6a040039fe830ad04a6173186e6b627))

## [0.5.0-alpha.3](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.2...kit/v0.5.0-alpha.3) (2026-09-05)


### ⚠ BREAKING CHANGES

* **cli:** unresolvable `help <topic>` exits 2 (USAGE) instead of 1 (GENERIC).
* **cli:** WithAPI without Auth on a non-loopback Addr (":8080", "0.0.0.0:…") is refused at validation with exit 2 unless services.api.insecure_remote / --insecure-remote is set.

### Features

* **api:** adopter control over projected command policy and exposure ([fd63fc9](https://github.com/hop-top/poly-kit/commit/fd63fc99080a57aef2c8731a0f12dadb1acc5c46))
* **api:** project reflected commands onto versioned REST with OpenAPI ([53f9b76](https://github.com/hop-top/poly-kit/commit/53f9b769bddbc12e8dda290dec89e8c7a14c4e2c))
* **api:** project reflected commands onto versioned REST with OpenAPI ([b917f13](https://github.com/hop-top/poly-kit/commit/b917f13546a3cd47c2323b6a433c7d61fb14ae1b))
* **cli:** bind the api service to loopback and refuse unauthenticated remote serving ([cc440b4](https://github.com/hop-top/poly-kit/commit/cc440b49937f88a914ca36d46e2659f25fc7766d))
* **cli:** Kit-owned serve parent, service registry option, WithAPI as the api service ([e5290a6](https://github.com/hop-top/poly-kit/commit/e5290a6a39cc51e8d82c0b1323051b987b4fc889))
* **cli:** let adopters set the socket policy gate ([a253e64](https://github.com/hop-top/poly-kit/commit/a253e6403599dd54215fa27798d369ecbed7a623))
* **cli:** prepare trees without executing and serve on a root factory ([b1c3637](https://github.com/hop-top/poly-kit/commit/b1c3637396f6b56a1f762620a92554cb30af43f9))
* **cli:** serve socket over a unix domain socket ([207a10d](https://github.com/hop-top/poly-kit/commit/207a10d06e9a3cdf856ecd50669f4eae046012db))
* **cmdreflect:** classify self-hosting commands ([83dcbe8](https://github.com/hop-top/poly-kit/commit/83dcbe848f568bb651e94bc0b805e6895f67f38e))
* **cmdsurface:** central permission gate and audit emission on the bridge ([d2ca916](https://github.com/hop-top/poly-kit/commit/d2ca9164771a4bdf9690202a24a77e9ba4305868))
* **cmdsurface:** isolate invocations and decode declared output ([5e5d139](https://github.com/hop-top/poly-kit/commit/5e5d1396a3eec03a25dc66825eeb5068cb91d368))
* **cmdsurface:** isolate invocations and decode declared output ([f62164d](https://github.com/hop-top/poly-kit/commit/f62164da2513d95234d824e91f605f5dbc8bf0e2))
* **cmdsurface:** refuse interactive and self-hosting leaves at the bridge ([159e0c2](https://github.com/hop-top/poly-kit/commit/159e0c21d300dbb9f529223d9eb2e58c98c94eea))
* **kit:** serve the document engine as the api service ([74c7b1e](https://github.com/hop-top/poly-kit/commit/74c7b1e60136750f8accd6cb193404af4ccf7ff6))
* **output:** GenericError constructor and ExitGeneric for the exit-1 class ([524002d](https://github.com/hop-top/poly-kit/commit/524002d606a45765f398370757d0f7c4c2ce8ae1))
* **php:** port the serve supervisor and service selector ([d2d7564](https://github.com/hop-top/poly-kit/commit/d2d75647aa918cacf5a727e63cc14b2d810232b8))
* **py:** port the serve supervisor and service selector ([8386820](https://github.com/hop-top/poly-kit/commit/8386820112b64fc56bfe202440594e607bf6cc81))
* **reflect:** canonical command descriptor with non-invocable reasons ([de2b05c](https://github.com/hop-top/poly-kit/commit/de2b05cbf20565a6e2a45b0acaeb0395b20f42db))
* **reflect:** canonical command descriptor with non-invocable reasons ([1b73e4a](https://github.com/hop-top/poly-kit/commit/1b73e4a19228e34565701f91b9e8ceb971820f2c))
* **rs:** mount serve as a clap command ([60f6099](https://github.com/hop-top/poly-kit/commit/60f6099df9159d1c3821d9de642da787dadf0a04))
* **rs:** mount serve as a clap command ([eb8c140](https://github.com/hop-top/poly-kit/commit/eb8c140bff60cf74f31cdce4c3d16b30dda12e56))
* **rs:** serve supervisor and service lifecycle ([8a20b5d](https://github.com/hop-top/poly-kit/commit/8a20b5d17e9374400fd00e7ccf0cb2cc03101c49))
* **serve:** contract types, registry seam, selection resolution ([ba00b6f](https://github.com/hop-top/poly-kit/commit/ba00b6f7f0e869616204cbbc855bc46dd280a084))
* **serve:** supervisor with ordered start, readiness, and policy-driven stop ([3ac2898](https://github.com/hop-top/poly-kit/commit/3ac2898d3aa744621dad536675dc650f76d7f59d))
* **serve:** supervisor with ordered start, readiness, and policy-driven stop ([281656f](https://github.com/hop-top/poly-kit/commit/281656fd0694fb4d85c433d80962f7b919bb7e40))
* **serve:** transport-service registration seam ([9a9a7ba](https://github.com/hop-top/poly-kit/commit/9a9a7ba0b157fb06af9c62e4d5d690a8e5ce9c26))
* **serve:** transport-service registration seam ([cfa4dab](https://github.com/hop-top/poly-kit/commit/cfa4dab34cbeca16530e78067f2cbe09f8ab27d9))
* **socket:** verified identity, per-connection cancellation, DENIED code ([a52c0a1](https://github.com/hop-top/poly-kit/commit/a52c0a11b564ca6cc5605d97da427c5b0ec3cc9d))
* **templates:** make the cli-go tier-3 root a served kit root ([5fe0ac5](https://github.com/hop-top/poly-kit/commit/5fe0ac577e9c39e8ceabceabeb0c7abc7a47b42a))
* **templates:** make the cli-go tier-3 root a served kit root ([bab0557](https://github.com/hop-top/poly-kit/commit/bab055796b32010645a0513a17da299e3157f0d6))
* **templates:** ship an agent-facing AGENTS.md in cli-go projects ([de6ad86](https://github.com/hop-top/poly-kit/commit/de6ad86db2976b16942415bd401b3efa53f10158))
* **templates:** ship an agent-facing AGENTS.md in cli-go projects ([d10889d](https://github.com/hop-top/poly-kit/commit/d10889d43adc684d881746913c254ee7d0b291ec))
* **transport:** serve commands over a unix domain socket ([9e7f6c7](https://github.com/hop-top/poly-kit/commit/9e7f6c706d01a8ba34a1b6d01ab6b7c176146488))
* **transportsvc:** resolve bridge options at start ([6ca6e57](https://github.com/hop-top/poly-kit/commit/6ca6e578d88688620c32627730ddba95947f9a83))
* **ts:** serve cross-language contract and TypeScript implementation ([165a82a](https://github.com/hop-top/poly-kit/commit/165a82a97d8640d58448d67e88d9ec98e3e5fa05))


### Bug Fixes

* **api:** carry confirmation as the command's own flags over REST ([522bab5](https://github.com/hop-top/poly-kit/commit/522bab50074de5f41a941f701fd5c69a6024bdb7))
* **cli:** annotate the token leaves so an authenticating root validates ([c6e344c](https://github.com/hop-top/poly-kit/commit/c6e344cef1c7a9ed5076eff9eb6c2002a738d234))
* **cli:** assert the taxonomy exit code for a socket refusal ([6b5ed8e](https://github.com/hop-top/poly-kit/commit/6b5ed8eb661566648766e7233bb3eae2cfeeafff))
* **cli:** classify cobra argument and flag errors as USAGE ([38eeaba](https://github.com/hop-top/poly-kit/commit/38eeabadedf2f5e72531d518d2501ce965249389))
* **cli:** classify cobra argument and flag errors as USAGE ([fc308ea](https://github.com/hop-top/poly-kit/commit/fc308ea4958569a2b6ff00d99d98a48e1e5ab89d))
* **cli:** honour a help flag ahead of an unknown subcommand ([0885012](https://github.com/hop-top/poly-kit/commit/08850121e6e9b9d24a4632ec0d30ab4e8310a84f))
* **cli:** list the api service as the supervisor resolves it ([6209da5](https://github.com/hop-top/poly-kit/commit/6209da555d7523ae457defd21e6241a10f3ec2f1))
* **cli:** refuse unknown subcommand under a non-runnable parent ([93f7722](https://github.com/hop-top/poly-kit/commit/93f7722f353504a353f6e55bcbd003942ad8c2d0))
* **cli:** refuse unknown subcommand under a non-runnable parent ([7069c8b](https://github.com/hop-top/poly-kit/commit/7069c8b7e0a2434c86c5590907d79cf9cd46a2c0))
* **cli:** reset flags to defaults before a repeat Execute ([e80e8fa](https://github.com/hop-top/poly-kit/commit/e80e8fa324ddf000a34f8e61730f06aeab4ce041))
* **cli:** resolve `help <name>` as command path before group id ([38f0341](https://github.com/hop-top/poly-kit/commit/38f03418f59b2fb85dd539ac546f34e8159ff0f3))
* **cmdreflect:** classify serve as self-hosting at any depth ([d82b640](https://github.com/hop-top/poly-kit/commit/d82b6405a326b1253ac451f0b75c5149c47037ba))
* **cmdreflect:** skip nameless commands ([39c43a0](https://github.com/hop-top/poly-kit/commit/39c43a06626aafd00a793160295126eb6d4602fb))
* **cmdsurface:** clear Changed on callback-backed flags when resetting ([1281dfe](https://github.com/hop-top/poly-kit/commit/1281dfe6d91303a1ec059fc7794ab0f6fcd9d18b))
* **cmdsurface:** decode confirm-state MAC canonically ([a0ca7bf](https://github.com/hop-top/poly-kit/commit/a0ca7bfc41ac675daba3acc889e70351a8eba2fe))
* **cmdsurface:** derive in-process exit code from the error ([916d917](https://github.com/hop-top/poly-kit/commit/916d917906a6088576a11cb4ceea033644eb92d0))
* **make:** fail test-go-race when go list does not fully resolve ([4d82bb1](https://github.com/hop-top/poly-kit/commit/4d82bb13d93faebe46b7f7ca10708569bf058441))
* **parity:** record and implement serve --enable/--disable and timeout flags ([e38b143](https://github.com/hop-top/poly-kit/commit/e38b143c77771c7abe088557f058be81922dd70a))
* **parity:** record serve --enable/--disable and timeout flags as behaviors ([64b637a](https://github.com/hop-top/poly-kit/commit/64b637a921fb8a65d55cc90f3e5a531185f64159))
* **release:** let the python updater write PEP 440 into pyproject.toml ([1a20cf3](https://github.com/hop-top/poly-kit/commit/1a20cf3d0261a21b75f462cd43d71149a58aaaca))
* **routellm:** reject zero-length config reads in watcher ([319f44a](https://github.com/hop-top/poly-kit/commit/319f44aeb5eb1cc636f229f03f3a6c16d02a0546))
* **routellm:** reject zero-length config reads in watcher ([e9c93f6](https://github.com/hop-top/poly-kit/commit/e9c93f6fbe66fb3b4d4cbfb8dda4a0917ae59ad5))
* **serve:** make stop-abandonment observable, deflake supervisor tests ([ffe13e0](https://github.com/hop-top/poly-kit/commit/ffe13e00fb015f6b5df8a86781e2461577d9bb3a))
* **serve:** report a self-stopping service stopped once ([3f0600e](https://github.com/hop-top/poly-kit/commit/3f0600e8ce8e1c03ddbe50e37a9e3c3fa3b164e2))
* **serve:** run a second serve on the same Root under its own context ([c63d4d3](https://github.com/hop-top/poly-kit/commit/c63d4d3000a0ab3bcc6e8cc20cd664b8b5205301))
* **templates:** make check-mirror-sync portable to GNU diff ([15840bb](https://github.com/hop-top/poly-kit/commit/15840bbded82c871ba838d0a48d0fe5865027769))
* **templates:** ship version.go as .tmpl; mirror is a verbatim copy ([f68ce2c](https://github.com/hop-top/poly-kit/commit/f68ce2c591a9c9e3f2d54c70f05e1a4014bd841e))
* **templates:** ship version.go as .tmpl; mirror is a verbatim copy ([456f63f](https://github.com/hop-top/poly-kit/commit/456f63f7a31ee13291e5e3b0a8ad5939230d36d5))
* **templates:** stop the agent doc's opener from hanging its reader ([9729a92](https://github.com/hop-top/poly-kit/commit/9729a923f43fea45e9e3e69de7600ed8fd1a8efc))
* **transport:** drop redundant socket unlink on close ([a6c5976](https://github.com/hop-top/poly-kit/commit/a6c5976c3e1bb8fc689072fec463b1cb51e9b6ac))
* **xdg:** serialize adrg/xdg resolves to end global-state race ([dadf5f5](https://github.com/hop-top/poly-kit/commit/dadf5f5440006dbde49d08da200d3297ed10ae70))
* **xdg:** serialize adrg/xdg resolves to end global-state race ([e787673](https://github.com/hop-top/poly-kit/commit/e787673dc777fda386094c2ef0fc5a8c92bf93c0))

## [0.5.0-alpha.2](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.1...kit/v0.5.0-alpha.2) (2026-09-04)


### ⚠ BREAKING CHANGES

* **cli:** `--profile` and `--instance` are no longer accepted and now error as unknown flags. No caller referenced the removed Go helpers.
* **util:** observable behaviour of ParseUntil/ParseUntilAt/ParseSince/ ParseSinceAt changes for month and year units when the reference day-of-month does not exist in the target month. Previously rolled forward into the next month; now clamps to the last valid day. Examples: "in 1 month" on 2026-01-31 was 2026-03-03, now 2026-02-28; "1 year ago" on 2028-02-29 was 2027-03-01, now 2027-02-28. Unaffected when the day exists in the target month.
* **util:** observable behaviour of ParseUntil/ParseUntilAt/ParseSince/ ParseSinceAt changes for month and year units when the reference day-of-month does not exist in the target month. Previously rolled forward into the next month; now clamps to the last valid day. Examples: "in 1 month" on 2026-01-31 was 2026-03-03, now 2026-02-28; "1 year ago" on 2028-02-29 was 2027-03-01, now 2027-02-28. Unaffected when the day exists in the target month.
* **tasks:** `Extension.Handler` removed; `Extension.Attach` now returns error. Hosts mount the SDK handler directly.
* **conformance:** `kit conformance` and `kit conformance grade` exit codes renumbered; consumers pinning 2/3/4/5 must update or pin an earlier kit release.
* **output:** ExitProvenanceMissing now 65 (was 6); exit 6 now means transient/retryable. Consumers branching on exit 6 for provenance refusals must switch to 65.
* **output:** structured error envelopes now emit a transience key; consumers pinning exact stderr JSON/YAML must account for it.
* **redact:** `Redactor.Allow` is removed — call `AllowExact` with the full literal value each prefix stood in for. Rule packs using the TOML `allowlist` key still load, but the key is ignored and exempts nothing; migrate entries to `allowlist_exact`.
* **redact:** `Allow` and the TOML `allowlist` key are deprecated and will be removed. Migrate to `AllowExact` / `allowlist_exact`, replacing prefixes with the full literal values they stood in for.

### Features

* **cli:** drop unused `--profile` and `--instance` globals ([0121ecf](https://github.com/hop-top/poly-kit/commit/0121ecf8c52c3363bedad1e718ecbde8ddeb4991))
* **cli:** enforce --offline at the transport layer ([473c877](https://github.com/hop-top/poly-kit/commit/473c87757fbaeae3c149d148950b6198e5664ec1))
* **cli:** offline/profile/instance globals + offline opt-out override ([8fbbb53](https://github.com/hop-top/poly-kit/commit/8fbbb53a627797434ee9a9c7101ca6cd3f2f922a))
* **cmdsurface:** add WithMCPConfirmationKey option ([7735b7d](https://github.com/hop-top/poly-kit/commit/7735b7db538a0dc7c7551b1a41357fe6fdbb09ab))
* **cmdsurface:** enforce Mcp-Method/Mcp-Name header validation ([930300f](https://github.com/hop-top/poly-kit/commit/930300f7b9a987b00891c3b195d9612543d199f4))
* **cmdsurface:** era-detection dispatch seam for dual-spec MCP mount ([09e3b8a](https://github.com/hop-top/poly-kit/commit/09e3b8a8961a48b493bb7a4b691626c848f848b1))
* **cmdsurface:** implement 2026-07-28 modern MCP handler ([be95720](https://github.com/hop-top/poly-kit/commit/be95720425c65d6543c32cdc2cb1f27eb0cd8505))
* **cmdsurface:** mrtr elicitation confirmation on modern mcp calls ([4c667b5](https://github.com/hop-top/poly-kit/commit/4c667b53109db7b29785093119a9184749a64afb))
* **cmdsurface:** RFC 9207 issuer validation on OAuth callback ([21c4e98](https://github.com/hop-top/poly-kit/commit/21c4e98b94edbd4f02cce267ab3e4a6989501b1b))
* **conformance:** add cassette recorder library ([b3ba0ee](https://github.com/hop-top/poly-kit/commit/b3ba0ee18122a802a77e89d39927ae3c55e526af))
* **conformance:** align exit codes with shared taxonomy ([2822591](https://github.com/hop-top/poly-kit/commit/2822591d807bf4aeb1d620eeead2098fd8c70e8c))
* **conformance:** grade svc uploads with the real scenario grader ([1fe3faf](https://github.com/hop-top/poly-kit/commit/1fe3faf359fd3696ab6002f954bf18bf2e3b2880))
* **conformance:** implement harness record CLI leaf ([a75c41c](https://github.com/hop-top/poly-kit/commit/a75c41c33cc77d5035ed0d832ff27db24c183b74))
* **console/output:** add WithCols render option for column projection ([2326c78](https://github.com/hop-top/poly-kit/commit/2326c78fa36c228b538b6d7ab58f4c16475b1d9b))
* **httpcache:** pin cache-key derivation as cross-language fixture ([5081a69](https://github.com/hop-top/poly-kit/commit/5081a6936a429c95c3602d97ff99b779bd0561b7))
* **init:** 12fcc CI gate template + follow-up step; badge file -&gt; .12fc.json ([98994b6](https://github.com/hop-top/poly-kit/commit/98994b6adc055737c14fdaaa9f4dee810b4b0c57))
* **init:** compose shared template + managed blocks into scaffolds ([536e88b](https://github.com/hop-top/poly-kit/commit/536e88baff577b30ab632bcc030b5f54a92bc442))
* **init:** hop-aware augment — dirty-tree guard + branch in summary ([9fd32f1](https://github.com/hop-top/poly-kit/commit/9fd32f1b0a5fd2ce7a2dbd8a915ba01bf3066842))
* **llm:** classifier stage in front of provider picker ([02e7d4a](https://github.com/hop-top/poly-kit/commit/02e7d4a47c8ac90e996a304f24cff2daf9042bd6))
* **mcp-tasks:** add standalone SEP-2663 tasks extension module ([6dc08ce](https://github.com/hop-top/poly-kit/commit/6dc08ce2a41d102b918696601d9653e9e00ee7ec))
* **mcpsdk:** add SDK-backed MCP surface ([ab0c589](https://github.com/hop-top/poly-kit/commit/ab0c589b4d2929c21d6cf9dedc19cc8ad96beba5))
* **mcpsdk:** bind task-eligible leaves through tasks extension ([5c05733](https://github.com/hop-top/poly-kit/commit/5c05733e7d374345545ab68210ce4c38908b970d))
* **mcpsdk:** full SDK capability pass-through, live tool list, progress streaming ([b3ba755](https://github.com/hop-top/poly-kit/commit/b3ba755e13c8950f0dce4f6e8a2f436fffaac30f))
* merge offline-transport ([9c20087](https://github.com/hop-top/poly-kit/commit/9c20087cab95e8006929155d1c59c1a3afb20738))
* merge offline-transport ([6fa2303](https://github.com/hop-top/poly-kit/commit/6fa2303f7aa212d8ec2fb88ee1f200c54b9e2107))
* **netpolicy:** exempt logging-class egress from `--offline` ([10ac5cc](https://github.com/hop-top/poly-kit/commit/10ac5cc5abc458dd61297fa92f5fa465db575486))
* **output:** add transience class to structured error envelope ([cb54d56](https://github.com/hop-top/poly-kit/commit/cb54d565968071b54e53c64538dedf9c294f61e3))
* **output:** assign exit 6 to transient failures, move provenance to 65 ([deb2b3c](https://github.com/hop-top/poly-kit/commit/deb2b3cc78a3cfe641c36d33d4a07daee8dfcaee))
* **output:** retain wrapped error for errors.Is matching ([c6c11fa](https://github.com/hop-top/poly-kit/commit/c6c11fa4372e14693f2ccb6a8205d18807524d61))
* **output:** retain wrapped error for errors.Is matching ([f710706](https://github.com/hop-top/poly-kit/commit/f71070629887fc9074fb5607371fb8418a2ce991))
* **py:** enforce `--offline` at the urllib layer ([537c1f3](https://github.com/hop-top/poly-kit/commit/537c1f3d51b56df28e19af690ee650e14bf0c0bd))
* **redact:** add AllowExact, deprecate substring allowlists ([891fd2d](https://github.com/hop-top/poly-kit/commit/891fd2defe305e5f072abf9f2cb32d3d7f85b95e))
* **redact:** remove substring allowlists ([7397246](https://github.com/hop-top/poly-kit/commit/73972464fb425e66d87f034ce55d2ce3cfc26d10))
* **router:** classifier adapters for the picker seam ([8dbce9e](https://github.com/hop-top/poly-kit/commit/8dbce9e34bfb2b8e3cf56201649add42ca9f8ae4))
* **rs:** add sqlstore typed kv store over sqldb ([acbf0a6](https://github.com/hop-top/poly-kit/commit/acbf0a673573d6adb2403505096ddb6b4b258885))
* **ts:** enforce --offline at the fetch layer ([baf17b2](https://github.com/hop-top/poly-kit/commit/baf17b2ab53c893533f440cac56806c437bb5cb8))
* **ts:** serve dual-spec MCP surface ([e9f9ada](https://github.com/hop-top/poly-kit/commit/e9f9ada729d20164facffefcf11f86514887223f))


### Bug Fixes

* **blob/local:** atomic Put via temp file + rename ([0f4afd6](https://github.com/hop-top/poly-kit/commit/0f4afd6a3598a94137070cc1909531d14294dfcd))
* **build:** realign php composer.lock, guard drift in CI ([cd9faed](https://github.com/hop-top/poly-kit/commit/cd9faedfc0337dec4c0c94736680abad9e893838))
* **ci:** match release PRs by base+author, not exact head ref ([9f68eff](https://github.com/hop-top/poly-kit/commit/9f68eff6f48f6e9872e4e53445c1e31f071fa78e))
* **ci:** mirror-sync false-positives on the documented .go/.tmpl rename ([e3a2ca7](https://github.com/hop-top/poly-kit/commit/e3a2ca7e3b7e6ba928fa023790387906bd23d7ba))
* **ci:** promote gate skips PRs that leave prerelease-type untouched ([62f0937](https://github.com/hop-top/poly-kit/commit/62f09372bcaeb945b250750fb4b14cc995899d4b))
* **ci:** repair release promotion gate trigger path and stage compare ([eb1897e](https://github.com/hop-top/poly-kit/commit/eb1897ed8dfbe0084fa2da5fd5683bf02d163784))
* **ci:** repair release promotion gate trigger path and stage compare ([3427c8a](https://github.com/hop-top/poly-kit/commit/3427c8a71877df66ee8f2c7a85abd9deb35fa6ad))
* **cli:** drop lipgloss compat import; resolve adaptive colors lazily ([bb8f2ed](https://github.com/hop-top/poly-kit/commit/bb8f2ed16295173c1d14390b314478ed2dd631fb))
* **cli:** retain sentinel through AsCLIError passthrough ([23f7c81](https://github.com/hop-top/poly-kit/commit/23f7c81ce47025b10665d37c56ee3841ea08505d))
* **cli:** scope netglobals to the go parity contract ([74f6a04](https://github.com/hop-top/poly-kit/commit/74f6a0457339a08ca7233b8a85fc7d65eb84c924))
* **cmdsurface:** run V7 header check before params decode; reject conflicting duplicate headers ([197faa3](https://github.com/hop-top/poly-kit/commit/197faa3033876c7f9d51c6df95e9b69c74f91d67))
* **codeowners:** point release-config ownership at .github/ paths ([25ea3bd](https://github.com/hop-top/poly-kit/commit/25ea3bd111aa92d59a727ba529e98d99bcad9592))
* **config:** normalise string list answers on the resolve-failed path ([4485d69](https://github.com/hop-top/poly-kit/commit/4485d69b7ca3cb6452f596451c5c00344d98ef43))
* **config:** preserve anchors and stop lossy int coercion ([38bd034](https://github.com/hop-top/poly-kit/commit/38bd0342d95675874baf2540bcaae786d9ad750a))
* **config:** preserve scalar types when reading config values ([2a7b137](https://github.com/hop-top/poly-kit/commit/2a7b137575f7cdc6d2f24f4af88f0a83471fa75f))
* **config:** typed scalar writes via SetValue and ParseScalar ([ea8fed9](https://github.com/hop-top/poly-kit/commit/ea8fed95ec53fc78dc201d0f1a6614fa35b954dc))
* **config:** whitelist resolvable scalar tags in Get ([3a61cbe](https://github.com/hop-top/poly-kit/commit/3a61cbe6b36b18268bb6b072f871ce81ea6854cd))
* **config:** write typed values from pkl config wizard ([ecdac5b](https://github.com/hop-top/poly-kit/commit/ecdac5b4c8733c4a2ab09aa4f566a40e5cdead9e))
* **conformance:** align grade client wire contract with svc ([630010f](https://github.com/hop-top/poly-kit/commit/630010f1d258d0d1cf322acf5ab4c9d784dbf674))
* **conformance:** AssertCLI walks signature validation ([7ecd548](https://github.com/hop-top/poly-kit/commit/7ecd548ffbafe252df043bb8705c0bd8a8046bdd))
* **conformance:** consistent symlink path prefix, no silent under-scan on race ([dc9be79](https://github.com/hop-top/poly-kit/commit/dc9be79670e2d1c1aab28eec36cfc050e176e11a))
* **conformance:** decode per-assertion traces in grade client ([f6eb609](https://github.com/hop-top/poly-kit/commit/f6eb609651428bea87f83ae7ef1f398ac37c9a30))
* **conformance:** expand directories passed to verify-no-leak --paths ([555e15f](https://github.com/hop-top/poly-kit/commit/555e15f684223ddfce08e013a3f85a9e42a8da36))
* **conformance:** follow symlinked directory roots in verify-no-leak --paths ([3567f8d](https://github.com/hop-top/poly-kit/commit/3567f8d5fdbb702e844a4a09e7805fde3192f86a))
* **conformance:** follow symlinked directory roots in verify-no-leak --paths ([f225456](https://github.com/hop-top/poly-kit/commit/f2254567c312fafe0fc2f9ef97424578b2e559ab))
* **conformance:** verify-no-leak recurses --paths directories ([dc6d056](https://github.com/hop-top/poly-kit/commit/dc6d056e3f92d2f9781a07cd508e7300c486d945))
* **hooks:** test nested modules from their own dir in pre-push ([189ec65](https://github.com/hop-top/poly-kit/commit/189ec653348bbd038e118c8bbd1acf1d91da87a3))
* **idemstore:** inject clock to deterministically test TTL expiry ([6582ccb](https://github.com/hop-top/poly-kit/commit/6582ccbc93efd69f5e765bd111b4e3b7fdc4c485))
* **init:** allow linked worktrees of bare repos ([02d1714](https://github.com/hop-top/poly-kit/commit/02d1714d5eed023cf4652a18a094fa3b116744ec))
* **init:** non-interactive git-hop under --yes; step-aware abort context ([4a9c906](https://github.com/hop-top/poly-kit/commit/4a9c906d3a38e56b86d56d652882f7de4749706a))
* **init:** point 12fcc next-steps at the real fetch path ([7a25f1a](https://github.com/hop-top/poly-kit/commit/7a25f1a01ae5437abd783f563acb8aba65f320b5))
* **init:** point 12fcc next-steps at the real fetch path ([42c8c52](https://github.com/hop-top/poly-kit/commit/42c8c52235c8e3a15a42b4b9f6af734d4a07d4fb))
* **init:** refuse bare repo ROOT explicitly ([ec0f3c4](https://github.com/hop-top/poly-kit/commit/ec0f3c4fd542f08417fa7123ade2f9d29024a8c5))
* **init:** TestDetect_BareWorktree asserted the wrong mode ([278b6e2](https://github.com/hop-top/poly-kit/commit/278b6e208038eec55207cfc03f7df105a5059537))
* **mcp:** build a fresh server per wire-fixture case ([886d044](https://github.com/hop-top/poly-kit/commit/886d044e7fd97479ddae7ef15ca14062d4c9f1ee))
* **mcpsdk:** pin tasks canary to exact wire behavior ([0ea0d06](https://github.com/hop-top/poly-kit/commit/0ea0d064f42ad9341356cb7ae47a45aa25f69309))
* **output:** honor --cols order in json/yaml ([0f3f6b9](https://github.com/hop-top/poly-kit/commit/0f3f6b965acea5c40a4b4e57ad051b7523d0d6e8))
* **output:** honor --cols order in table/csv/text ([135b351](https://github.com/hop-top/poly-kit/commit/135b351ea591dffa4cae2f14b6b5b45909d1d017))
* **output:** materialise option defaults and unwrap flat formats ([d9ea493](https://github.com/hop-top/poly-kit/commit/d9ea493fec10091e59cf53b83fc01b6d010590bb))
* **output:** preserve CR and LF verbatim in go csv fields ([30d71b1](https://github.com/hop-top/poly-kit/commit/30d71b1fcfa699acc472e1880224732893d9e04a))
* **output:** preserve provenance envelope and validate cols in Render ([190cdf5](https://github.com/hop-top/poly-kit/commit/190cdf531b4caf95ba0fac34961b5dcaf7f94b4b))
* **output:** preserve provenance envelope and validate cols in Render ([f6bbc1f](https://github.com/hop-top/poly-kit/commit/f6bbc1f11a151aad610744c1e3e79e3a7c807423))
* **output:** reject cols that Render/WithCols can't honor instead of leaking or panicking ([3fb6326](https://github.com/hop-top/poly-kit/commit/3fb632640af4430b6d256a8f94904b12cc29afbd))
* **parity:** load verbosity/streams blocks, drop decorative table block ([e94d031](https://github.com/hop-top/poly-kit/commit/e94d031b61a229bb74ac1c6c2d7006aa847f8c4d))
* **peer:** poll mesh discovery instead of fixed sleep ([ac270a8](https://github.com/hop-top/poly-kit/commit/ac270a8dc0cd8199f39f33897ec876204d6451ef))
* **policy:** implement AsCLIError on PolicyDeniedError ([67f0096](https://github.com/hop-top/poly-kit/commit/67f0096668b42119b76fe7d9c5a21f942091f8a0))
* **policy:** implement AsCLIError on PolicyDeniedError ([e5b20bc](https://github.com/hop-top/poly-kit/commit/e5b20bcc3c053eea04231848c932a08ca1b9c551))
* **release:** make promote-release gate-safe and manifest-aware ([bcb5a77](https://github.com/hop-top/poly-kit/commit/bcb5a776c718801732f0472417ef11d03f07d0be))
* **rs:** store kv keys as TEXT for cross-language SQLite access ([08a3d17](https://github.com/hop-top/poly-kit/commit/08a3d17c5d2e0c073d45ec6d39ac9adad7d4973f))
* **tasks:** fail closed when StartTask runs without Attach ([9d8f0ff](https://github.com/hop-top/poly-kit/commit/9d8f0ffd645fc1bd9a1b7af30c46e9a9fb526d53))
* **tasks:** route tasks methods through SDK dispatch ([ee27633](https://github.com/hop-top/poly-kit/commit/ee276336e5bb70a0968d361bf10b3a82c2d6bcf4))
* **tasks:** validate routing headers instead of routing on them ([26d4c86](https://github.com/hop-top/poly-kit/commit/26d4c8662657cf517eaca45c02ce1d144a578909))
* **telemetry:** goimports grouping in sink_https.go ([c38877a](https://github.com/hop-top/poly-kit/commit/c38877ac5defac6a65392491776f89a1dd6082f2))
* **templates:** ci-go self-triggers and races with cgo enabled ([7295ecf](https://github.com/hop-top/poly-kit/commit/7295ecf61f4f29cc1e983f8a4db87c2726754641))
* **templates:** default 12fcc gate paths to repo root, not cmd/ ([499e25e](https://github.com/hop-top/poly-kit/commit/499e25ecdea1e190a823cde2bbc423751066a4b2))
* **templates:** default 12fcc gate paths to repo root, not cmd/ ([5b5e932](https://github.com/hop-top/poly-kit/commit/5b5e932c37d5b961a4e058237c81bde15e6f7aa5))
* **templates:** resolve clap Args name collision in cli-rs hello ([241233a](https://github.com/hop-top/poly-kit/commit/241233a8b791cde0c26209b1e8c16331aa1a5373))
* **ts:** re-export registerOutputFlags + dispatch from output subpath ([89711a2](https://github.com/hop-top/poly-kit/commit/89711a26b71a012930f91d03e03b7a0b5b4948ad))
* **util:** clamp month/year overflow instead of normalising ([301ef67](https://github.com/hop-top/poly-kit/commit/301ef678446e6af50bda00a4c7033d8140e9ad13))
* **util:** clamp month/year overflow instead of normalising ([f3feac7](https://github.com/hop-top/poly-kit/commit/f3feac7cd97caf3bb7aa44753043abd018dd1d51))

## [0.5.0-alpha.1](https://github.com/hop-top/poly-kit/compare/kit/v0.5.0-alpha.0...kit/v0.5.0-alpha.1) (2026-06-19)


### Features

* **storage/httpcache:** caching RoundTripper over kv TTLStore ([7ce6619](https://github.com/hop-top/poly-kit/commit/7ce6619c9f5d027c73f4ed5a84d2d98a1201bae5))

## [0.5.0-alpha.0](https://github.com/hop-top/poly-kit/compare/kit/v0.4.0-alpha.9...kit/v0.5.0-alpha.0) (2026-06-07)


### Bug Fixes

* **ci:** install kit-py dev extras in publish test-command ([#145](https://github.com/hop-top/poly-kit/issues/145)) ([8609b64](https://github.com/hop-top/poly-kit/commit/8609b640d1254d2d0bc5e6e582354ca8684bdc6f))

## [0.4.0-alpha.9](https://github.com/hop-top/poly-kit/compare/kit/v0.4.0-alpha.8...kit/v0.4.0-alpha.9) (2026-06-06)


### Bug Fixes

* **ci:** pass RELEASE_BOT_* secrets to publish-on-tag ([#132](https://github.com/hop-top/poly-kit/issues/132)) ([f911766](https://github.com/hop-top/poly-kit/commit/f911766b1427e9eaae19b491ca6338a220fc7e34))

## [0.4.0-alpha.8](https://github.com/hop-top/poly-kit/compare/kit/v0.4.0-alpha.7...kit/v0.4.0-alpha.8) (2026-06-06)


### Features

* **scaffold:** multi-holder copyright in LICENSE files ([#100](https://github.com/hop-top/poly-kit/issues/100)) ([07bdae7](https://github.com/hop-top/poly-kit/commit/07bdae749040b5b612fd1b7b9a27b668a6e1cd93))


### Bug Fixes

* **ci:** unstick Templates + verify-no-leak-audit workflows ([#131](https://github.com/hop-top/poly-kit/issues/131)) ([62df81a](https://github.com/hop-top/poly-kit/commit/62df81abd42c1839eaaad39f541089ceed553a02))

## [0.4.0-alpha.7](https://github.com/hop-top/poly-kit/compare/kit/v0.4.0-alpha.6...kit/v0.4.0-alpha.7) (2026-06-03)


### Features

* **conformance:** 12FCC badge writer + scaffold seed ([#118](https://github.com/hop-top/poly-kit/issues/118)) ([1bd2254](https://github.com/hop-top/poly-kit/commit/1bd22540f1aaf3052b19b7db35cbdfda7075d6c7))
* **console/cli:** WithFlagValidator persistent-flag middleware ([#116](https://github.com/hop-top/poly-kit/issues/116)) ([cd2a1bd](https://github.com/hop-top/poly-kit/commit/cd2a1bd37be301d85bc1060b49b0f608c5340b33))
* **llm:** pool routing primitives ([#115](https://github.com/hop-top/poly-kit/issues/115)) ([d7c1219](https://github.com/hop-top/poly-kit/commit/d7c121960c0a4925ae0ec6e32f51172471739ba4))
* **scaffold:** add php CI template + composer dependabot ecosystem ([#106](https://github.com/hop-top/poly-kit/issues/106)) ([4728a3e](https://github.com/hop-top/poly-kit/commit/4728a3eb7f908fd24ea413b2555771a47b096b34))
* **scaffold:** add shared gitattributes snippets per lang + common ([#101](https://github.com/hop-top/poly-kit/issues/101)) ([f5d1af5](https://github.com/hop-top/poly-kit/commit/f5d1af5ab8c6c97f872896f17cc31aa8a0a2e0f9))
* **scaffold:** emit per-lang composed .gitattributes with managed-block markers ([#102](https://github.com/hop-top/poly-kit/issues/102)) ([a08eb57](https://github.com/hop-top/poly-kit/commit/a08eb577908d050bfe32315d24a513c086261583))


### Bug Fixes

* **scaffold:** include php in init.sh polyglot lang lists ([#125](https://github.com/hop-top/poly-kit/issues/125)) ([1ad895f](https://github.com/hop-top/poly-kit/commit/1ad895f8eceb99b7602093de9679c90c96872386))
* **scaffold:** move php gitignore to shared mechanism ([#95](https://github.com/hop-top/poly-kit/issues/95)) ([792553c](https://github.com/hop-top/poly-kit/commit/792553c687a04318ff8954852e78483f0848cca3))
* **scaffold:** reconcile per-lang tiers.yaml gitignore mapping ([#96](https://github.com/hop-top/poly-kit/issues/96)) ([376f28a](https://github.com/hop-top/poly-kit/commit/376f28a9c4a4f2ddd756853ffe64a43bbf6c4f4e))
* **scaffold:** remove vestigial .gitignore entry from cli-php tiers.yaml ([#104](https://github.com/hop-top/poly-kit/issues/104)) ([d9f0bc1](https://github.com/hop-top/poly-kit/commit/d9f0bc1c1f6692b6f86b74f2573ebbf314c28a5b))
* **scaffold:** resync templates/ ↔ internal/template/builtins/ mirror drift ([#105](https://github.com/hop-top/poly-kit/issues/105)) ([4e3491f](https://github.com/hop-top/poly-kit/commit/4e3491f6770cd56568a12a94bee76b5d35e9567f))
* **scaffold:** wrap composed .gitignore in kit-managed block ([#98](https://github.com/hop-top/poly-kit/issues/98)) ([dfafdc8](https://github.com/hop-top/poly-kit/commit/dfafdc8aa887b06594febb620b43e3bbf3d1d2c7))
* **templates:** bump golangci-lint pin to v2.12 for Go 1.26+ targets ([#117](https://github.com/hop-top/poly-kit/issues/117)) ([6fa65ad](https://github.com/hop-top/poly-kit/commit/6fa65ad9b2c962037e0576dcca5d80feedc3064a))
* **workspace:** disable pnpm 11 confirmModulesPurge prompt ([#123](https://github.com/hop-top/poly-kit/issues/123)) ([397d2af](https://github.com/hop-top/poly-kit/commit/397d2af77ec0f3e458f9ed0a8dcaa672f36c158a))

## [0.4.0-alpha.6](https://github.com/hop-top/poly-kit/compare/kit/v0.4.0-alpha.5...kit/v0.4.0-alpha.6) (2026-05-26)


### Bug Fixes

* **shape:** exclude reserved verbs from TooManyTopLevelVerbs count ([#93](https://github.com/hop-top/poly-kit/issues/93)) ([a6dfef1](https://github.com/hop-top/poly-kit/commit/a6dfef1acbed97a6a684190d1fdbbe1a4c183a6a))

## [0.4.0-alpha.5](https://github.com/hop-top/poly-kit/compare/kit/v0.4.0-alpha.4...kit/v0.4.0-alpha.5) (2026-05-26)


### Bug Fixes

* **output:** gate header Bold on TableStyle.Header non-nil ([#88](https://github.com/hop-top/poly-kit/issues/88)) ([a79465e](https://github.com/hop-top/poly-kit/commit/a79465ec7ffcb681e4aa7e1b8aa74ae593076225))

## [0.4.0-alpha.4](https://github.com/hop-top/poly-kit/compare/kit/v0.4.0-alpha.3...kit/v0.4.0-alpha.4) (2026-05-24)


### Features

* **contracts:** typeid-v1 cross-language parity fixtures ([ee7ecfb](https://github.com/hop-top/poly-kit/commit/ee7ecfbc7d382095c18090b956d947b145f919ee))
* **go:** kit/core/id - typeid primitive ([bac233d](https://github.com/hop-top/poly-kit/commit/bac233dcbdedc15f968258b17bc6c89564b4fe91))
* **init:** add php & rs templates ([35459b6](https://github.com/hop-top/poly-kit/commit/35459b6e6f586bed3310d5acd5a06f18dd8129e9))
* **init:** generate after-PR hook with liveness probe and tlc follow-up ([#77](https://github.com/hop-top/poly-kit/issues/77)) ([ee4a26c](https://github.com/hop-top/poly-kit/commit/ee4a26c1c5e9112723949d99a0af92a8a5d1306d))
* **init:** generate guarded PR kit bus event workflows ([#78](https://github.com/hop-top/poly-kit/issues/78)) ([46cd80e](https://github.com/hop-top/poly-kit/commit/46cd80ed991afd839128dc6149eb1856071c7531))
* **ts:** kit-sdk/id — typeid primitive ([aff7d71](https://github.com/hop-top/poly-kit/commit/aff7d7138f26949033ebbd596cf605ad950db9ae))


### Bug Fixes

* **console/cli/config:** defer --format to inherited root global ([#80](https://github.com/hop-top/poly-kit/issues/80)) ([07c36d5](https://github.com/hop-top/poly-kit/commit/07c36d5d77db1cb2dc2e6deba91b0a2657d2def6))

## [0.4.0-alpha.3](https://github.com/hop-top/poly-kit/compare/kit/v0.4.0-alpha.2...kit/v0.4.0-alpha.3) (2026-05-20)


### Features

* **cli:** expose KIT_INVOKED_AS via root.InvokedAs() for caller-context-aware config ([#56](https://github.com/hop-top/poly-kit/issues/56)) ([006acfc](https://github.com/hop-top/poly-kit/commit/006acfc9e34f21e21fe5faa705f3d68b3e98fb6b))
* **telemetry:** consenting telemetry stack across kit-go + 4 SDKs ([d7d85dc](https://github.com/hop-top/poly-kit/commit/d7d85dce02e64c4bd6bcc4a424810d2dcc9c8fd6))


### Bug Fixes

* **githooks,sdk/ts:** pre-push gates lint-ts on TS-file changes + declare pnpm 11 allowBuilds (T-0183 unblock) ([#48](https://github.com/hop-top/poly-kit/issues/48)) ([a601885](https://github.com/hop-top/poly-kit/commit/a6018857b78bae7b504f74bee011cfba6b92e483))
* **sdk/php:** rename SemVer pre-release identifier experimental.1 -&gt; alpha.1 (T-0183) ([#49](https://github.com/hop-top/poly-kit/issues/49)) ([0b76224](https://github.com/hop-top/poly-kit/commit/0b76224d2c45f98b08591edc805c106b0c38d4c1))

## [0.4.0-alpha.2](https://github.com/hop-top/poly-kit/compare/kit/v0.4.0-alpha.1...kit/v0.4.0-alpha.2) (2026-05-17)


### Bug Fixes

* **sdk/rs:** gate api_test on api feature + wire Rust into PR CI ([#41](https://github.com/hop-top/poly-kit/issues/41)) ([789b875](https://github.com/hop-top/poly-kit/commit/789b875f63e51349f43aab8224798627a6385e0b))

## [0.4.0-alpha.1](https://github.com/hop-top/poly-kit/compare/kit/v0.4.0-alpha.0...kit/v0.4.0-alpha.1) (2026-05-17)


### Features

* initial public release ([#1](https://github.com/hop-top/poly-kit/issues/1)) ([12569d0](https://github.com/hop-top/poly-kit/commit/12569d0e12bd0ee97fb1cf9ee835b35b5eab0732))


### Bug Fixes

* **ci:** unblock release-please PRs ([#9](https://github.com/hop-top/poly-kit/issues/9)) ([6003668](https://github.com/hop-top/poly-kit/commit/6003668ad33e211281113045b141dc1bfe47d079))

## [0.2.0-alpha.0](https://github.com/hop-top/poly-kit/compare/kit/v0.1.0-alpha.0...kit/v0.2.0-alpha.0) (2026-05-16)


### Features

* initial public release ([#1](https://github.com/hop-top/poly-kit/issues/1)) ([12569d0](https://github.com/hop-top/poly-kit/commit/12569d0e12bd0ee97fb1cf9ee835b35b5eab0732))


### Bug Fixes

* **ci:** unblock release-please PRs ([#9](https://github.com/hop-top/poly-kit/issues/9)) ([6003668](https://github.com/hop-top/poly-kit/commit/6003668ad33e211281113045b141dc1bfe47d079))
