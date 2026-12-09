# jkv

jkv (Java Kit Version) is a China-network-friendly, cross-platform version manager for the Java ecosystem and developer tools. Install, switch, and pin Java, Maven, Gradle, Ant, Groovy, JMeter, Tomcat, Spring Boot CLI, and more with one CLI.

[中文](README.md) · [command reference](docs/commands.md) · [troubleshooting](docs/troubleshooting.md) · [security](SECURITY.md)

The current release is [`v0.0.4`](https://github.com/fishandsheep/jkv/releases/tag/v0.0.4). Core support covers Java (Temurin), Maven, and Gradle. Dragonwell, BiSheng, Ant, Groovy, JMeter, Tomcat, and Spring Boot CLI are beta; run `jkv list` for versions currently available on your platform.

## Quick start

```sh
curl -fsSL https://cnb.cool/fishandsheep/jkv/-/releases/download/v0.0.4/install.sh | sh
```

```powershell
irm https://cnb.cool/fishandsheep/jkv/-/releases/download/v0.0.4/install.ps1 | iex
```

The installer prefers CNB and falls back to GitHub only after a transfer failure; a checksum mismatch is terminal. Or download a binary from [Releases](https://github.com/fishandsheep/jkv/releases/latest), or run `go install github.com/fishandsheep/jkv/cmd/jkv@v0.0.4`. Binaries installed by `go install`, package managers, or manual copies are intentionally outside self-management.

Users on `v0.0.2` can reinstall or run `jkv self update`. Users on `v0.0.1` must run a `v0.0.2+` installer once to write the ownership receipt before upgrading.

Load a shell hook before switching versions:

```sh
eval "$(jkv init zsh)"
jkv install java 21-tem
jkv use java 21-tem
```

`--auto-env` applies a project `.jkvrc` on entering its directory and restores defaults on leaving:

```sh
eval "$(jkv init zsh --auto-env)"
```

## Everyday commands

```sh
jkv list java             # alias: jkv ls java
jkv install java 21-tem   # alias: jkv i
jkv use java 21-tem       # alias: jkv u; current shell
jkv default java 21-tem   # alias: jkv d; new shells
jkv exec java 21 -- java -version   # run a command with the jkv environment, no shell hook needed
jkv current               # alias: jkv c
jkv doctor
jkv self update           # alias: jkv s up
jkv self uninstall        # alias: jkv s rm; keeps installed tools
```

`jkv list <tool>` merges the signed catalog with local installations. Older installed versions remain visible and usable after they leave the online catalog. Any command accepts `-h` for its own usage.

Use `jkv env init` and `jkv env apply` to commit a project `.jkvrc`. Maven and Gradle dependency mirrors are configured separately with `jkv mirror <maven|gradle> --apply`.

## Catalog

jkv manages local downloads and installations. [jkv-catalog](https://github.com/fishandsheep/jkv-catalog) reviews versions, platforms, URLs, and checksums. jkv consumes signed catalog snapshots (the sole version source since v0.0.4) and never downloads or executes remote provider code. See [Catalog usage](docs/catalog.md).

For all commands, JSON output, exit codes, contribution guidance, and source policy, start from the [Chinese README](README.md).
