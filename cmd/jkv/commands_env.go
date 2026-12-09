package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/fishandsheep/jkv/internal/store"
)

func cmdEnv(s *store.Store, args []string) error {
	shell, args, err := shellFlag(args)
	if err != nil {
		return err
	}
	if shell == "" {
		shell = guessedShell()
	}
	rc := loadRuntimeCatalog(s)
	action := "defaults"
	if len(args) > 0 {
		action = args[0]
	}
	switch action {
	case "defaults":
		d, err := s.Defaults()
		if err != nil {
			return err
		}
		return printEnv(rc, s, d, shell, true, false)
	case "clear":
		return printClearEnv(rc, s, shell)
	case "init":
		if _, err := os.Stat(".jkvrc"); err == nil {
			return stateErrorf(".jkvrc 已存在")
		}
		d, err := s.Defaults()
		if err != nil {
			return err
		}
		var b strings.Builder
		b.WriteString("# jkv project versions\n")
		for _, k := range sortedKeys(d) {
			fmt.Fprintf(&b, "%s=%s\n", k, d[k])
		}
		if err := os.WriteFile(".jkvrc", []byte(b.String()), 0o644); err != nil {
			return err
		}
		fmt.Println("已创建 .jkvrc")
		return nil
	case "apply":
		path, rest, err := envFileFlag(args[1:])
		if err != nil {
			return err
		}
		if len(rest) > 0 {
			return usageErrorf("env apply 不支持参数 %q", rest[0])
		}
		d, err := readEnvFile(path, rc)
		if err != nil {
			return err
		}
		return printEnv(rc, s, d, shell, true, false)
	default:
		return usageErrorf("未知 env 动作 %q", action)
	}
}

// envFileFlag extracts --file <path> (default .jkvrc) from env arguments.
func envFileFlag(args []string) (string, []string, error) {
	path := ".jkvrc"
	var out []string
	for i := 0; i < len(args); i++ {
		if args[i] == "--file" {
			if i+1 >= len(args) {
				return "", nil, usageErrorf("--file 缺少值")
			}
			path = args[i+1]
			i++
			continue
		}
		if strings.HasPrefix(args[i], "--file=") {
			path = strings.TrimPrefix(args[i], "--file=")
			continue
		}
		out = append(out, args[i])
	}
	return path, out, nil
}

func readEnvFile(path string, rc *runtimeCatalog) (map[string]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, notFoundErrorf("未找到 %s；先运行 jkv env init", path)
		}
		return nil, err
	}
	m := map[string]string{}
	for n, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 || !rc.IsCandidate(strings.TrimSpace(parts[0])) || !validVersionValue(strings.TrimSpace(parts[1])) {
			return nil, usageErrorf("%s:%d 格式错误", path, n+1)
		}
		m[strings.TrimSpace(parts[0])] = strings.TrimSpace(parts[1])
	}
	return m, nil
}

var versionValueRE = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+_-]*$`)

func validVersionValue(value string) bool {
	return versionValueRE.MatchString(value) && !strings.ContainsAny(value, `/\`)
}

var homeVars = map[string]string{
	"java": "JAVA_HOME", "maven": "MAVEN_HOME", "gradle": "GRADLE_HOME", "ant": "ANT_HOME",
	"groovy": "GROOVY_HOME", "jmeter": "JMETER_HOME", "tomcat": "CATALINA_HOME", "springboot": "SPRING_HOME",
}

// printEnv prints the shell commands that activate the given versions.
// strict is for single-tool commands (use, default --shell): any failure is
// fatal so the user never gets a silently partial switch. Multi-tool flows
// (env defaults, env apply) pass strict=false: versions that cannot activate
// are skipped with a stderr warning so one bad entry does not block the rest.
func printEnv(rc *runtimeCatalog, s *store.Store, versions map[string]string, shell string, includeBin bool, strict bool) error {
	for _, candidate := range sortedKeys(versions) {
		version := versions[candidate]
		home, err := s.Home(candidate, version)
		if err != nil {
			if !strict {
				fmt.Fprintf(os.Stderr, "警告: 跳过 %s：%v\n", candidate, err)
				continue
			}
			return err
		}
		name := rc.homeEnv(candidate)
		if name == "" {
			err := stateErrorf("无法激活 %s：catalog 未声明 home_env；请更新 jkv 或向 jkv-catalog 补充数据", candidate)
			if !strict {
				fmt.Fprintf(os.Stderr, "警告: %v\n", err)
				continue
			}
			return err
		}
		switch shell {
		case "bash", "zsh", "sh":
			fmt.Printf("export %s=%s\n", name, shQuote(home))
			fmt.Printf("export %s=%s\n", currentVar(candidate), shQuote(version))
			fmt.Printf("export PATH=%s:$PATH\n", shQuote(filepath.Join(home, "bin")))
		case "powershell", "pwsh":
			fmt.Printf("$env:%s = %s\n", name, psQuote(home))
			fmt.Printf("$env:%s = %s\n", currentVar(candidate), psQuote(version))
			fmt.Printf("$env:Path = %s + [IO.Path]::PathSeparator + $env:Path\n", psQuote(filepath.Join(home, "bin")))
		case "fish":
			fmt.Printf("set -gx %s %s\n", name, fishQuote(home))
			fmt.Printf("set -gx %s %s\n", currentVar(candidate), fishQuote(version))
			fmt.Printf("set -gx PATH %s $PATH\n", fishQuote(filepath.Join(home, "bin")))
		default:
			return usageErrorf("不支持 shell %q", shell)
		}
	}
	if includeBin {
		bin := filepath.Join(s.Root, "bin")
		if shell == "powershell" || shell == "pwsh" {
			fmt.Printf("$env:JKV_DIR = %s\n$env:Path = %s + [IO.Path]::PathSeparator + $env:Path\n", psQuote(s.Root), psQuote(bin))
		} else if shell == "fish" {
			fmt.Printf("set -gx JKV_DIR %s\nset -gx PATH %s $PATH\n", fishQuote(s.Root), fishQuote(bin))
		} else {
			fmt.Printf("export JKV_DIR=%s\nexport PATH=%s:$PATH\n", shQuote(s.Root), shQuote(bin))
		}
	}
	return nil
}

func currentVar(candidate string) string {
	return "JKV_CURRENT_" + strings.ToUpper(strings.ReplaceAll(candidate, "-", "_"))
}

// printClearEnv prints the inverse of printEnv: unset the *_HOME and
// JKV_CURRENT_* variables and remove jkv-managed bin directories from PATH.
// JKV_DIR stays set because the PowerShell wrapper function depends on it.
func printClearEnv(rc *runtimeCatalog, s *store.Store, shell string) error {
	names := rc.Names()
	binDirs := []string{filepath.Join(s.Root, "bin")}
	for _, candidate := range names {
		versions, err := s.Installed(candidate)
		if err != nil {
			continue
		}
		for _, version := range versions {
			if home, homeErr := s.Home(candidate, version); homeErr == nil {
				binDirs = append(binDirs, filepath.Join(home, "bin"))
			}
		}
	}
	var vars []string
	for _, candidate := range names {
		if home := rc.homeEnv(candidate); home != "" {
			vars = append(vars, home)
		}
		vars = append(vars, currentVar(candidate))
	}
	switch shell {
	case "bash", "zsh", "sh":
		fmt.Printf("unset %s\n", strings.Join(vars, " "))
		quoted := make([]string, 0, len(binDirs))
		for _, dir := range binDirs {
			quoted = append(quoted, shQuote(dir))
		}
		fmt.Printf("for _d in %s; do PATH=\":$PATH:\"; PATH=\"${PATH//:\"$_d\":/:}\"; PATH=\"${PATH#:}\"; PATH=\"${PATH%%:}\"; done; unset _d\n", strings.Join(quoted, " "))
	case "powershell", "pwsh":
		for _, name := range vars {
			fmt.Printf("Remove-Item Env:%s -ErrorAction SilentlyContinue\n", name)
		}
		for _, dir := range binDirs {
			fmt.Printf("$env:Path = ($env:Path -split [IO.Path]::PathSeparator | Where-Object { $_ -ne %s }) -join [IO.Path]::PathSeparator\n", psQuote(dir))
		}
	case "fish":
		for _, name := range vars {
			fmt.Printf("set -e %s\n", name)
		}
		for _, dir := range binDirs {
			fmt.Printf("set PATH (string match -v -- %s $PATH)\n", fishQuote(dir))
		}
	default:
		return usageErrorf("不支持 shell %q", shell)
	}
	return nil
}

func cmdInit(args []string) error {
	autoEnv := false
	shell := ""
	for _, arg := range args {
		switch {
		case arg == "--auto-env":
			autoEnv = true
		case strings.HasPrefix(arg, "--"):
			return usageErrorf("init 不支持选项 %q", arg)
		case shell == "":
			shell = arg
		default:
			return usageErrorf("用法: jkv init <bash|zsh|fish|powershell> [--auto-env]")
		}
	}
	if shell == "" {
		return usageErrorf("用法: jkv init <bash|zsh|fish|powershell> [--auto-env]")
	}
	switch shell {
	case "bash":
		fmt.Printf(`jkv() {
  local _jkv_out _jkv_st
  case "$1" in
    use|u|default|d)
      _jkv_out=$(command jkv "$@" --shell bash); _jkv_st=$?
      eval "$_jkv_out"; return $_jkv_st ;;
    env|e)
      if [ "${2:-}" = "init" ]; then command jkv "$@";
      else
        _jkv_out=$(command jkv "$@" --shell %s); _jkv_st=$?
        eval "$_jkv_out"; return $_jkv_st
      fi ;;
    *) command jkv "$@" ;;
  esac
}
_jkv_complete() {
  local -a words
  words=( "${COMP_WORDS[@]:1:COMP_CWORD}" )
  COMPREPLY=()
  while IFS= read -r item; do COMPREPLY+=( "$item" ); done < <(command jkv __complete "${words[@]}")
}
complete -F _jkv_complete jkv
eval "$(command jkv env --shell bash)"
`, shell)
		if autoEnv {
			fmt.Print(`# jkv auto env: 进入含 .jkvrc 的目录自动应用，离开时恢复默认版本
__jkv_auto_env() {
  if [ "$PWD" = "${JKV_AUTO_LAST_DIR:-}" ]; then return 0; fi
  if [ -f .jkvrc ]; then
    eval "$(command jkv env --shell bash apply 2>/dev/null)" && JKV_AUTO_LAST_PROJECT=1
  elif [ "${JKV_AUTO_LAST_PROJECT:-0}" = 1 ]; then
    eval "$(command jkv env --shell bash defaults 2>/dev/null)"
    JKV_AUTO_LAST_PROJECT=0
  fi
  export JKV_AUTO_LAST_PROJECT JKV_AUTO_LAST_DIR="$PWD"
}
if [[ $(declare -p PROMPT_COMMAND 2>/dev/null) == "declare -a"* ]]; then
  [[ " ${PROMPT_COMMAND[*]} " == *" __jkv_auto_env "* ]] || PROMPT_COMMAND+=('__jkv_auto_env')
else
  case ";${PROMPT_COMMAND:-};" in *";__jkv_auto_env;"*) ;; *) PROMPT_COMMAND="__jkv_auto_env${PROMPT_COMMAND:+;$PROMPT_COMMAND}" ;; esac
fi
__jkv_auto_env
`)
		}
	case "zsh":
		fmt.Print(`jkv() {
  local _jkv_out _jkv_st
  case "$1" in
    use|u|default|d)
      _jkv_out=$(command jkv "$@" --shell zsh); _jkv_st=$?
      eval "$_jkv_out"; return $_jkv_st ;;
    env|e)
      if [ "${2:-}" = "init" ]; then command jkv "$@";
      else
        _jkv_out=$(command jkv "$@" --shell zsh); _jkv_st=$?
        eval "$_jkv_out"; return $_jkv_st
      fi ;;
    *) command jkv "$@" ;;
  esac
}
_jkv_complete() {
  local -a replies
  replies=("${(@f)$(command jkv __complete "${(@)words[2,CURRENT]}")}")
  compadd -- "${replies[@]}"
}
if (( ! $+functions[compdef] )); then
  autoload -Uz compinit && compinit
fi
compdef _jkv_complete jkv
eval "$(command jkv env --shell zsh)"
`)
		if autoEnv {
			fmt.Print(`# jkv auto env: 进入含 .jkvrc 的目录自动应用，离开时恢复默认版本
__jkv_auto_env() {
  if [ "$PWD" = "${JKV_AUTO_LAST_DIR:-}" ]; then return 0; fi
  if [ -f .jkvrc ]; then
    eval "$(command jkv env --shell zsh apply 2>/dev/null)" && JKV_AUTO_LAST_PROJECT=1
  elif [ "${JKV_AUTO_LAST_PROJECT:-0}" = 1 ]; then
    eval "$(command jkv env --shell zsh defaults 2>/dev/null)"
    JKV_AUTO_LAST_PROJECT=0
  fi
  export JKV_AUTO_LAST_PROJECT JKV_AUTO_LAST_DIR="$PWD"
}
autoload -Uz add-zsh-hook
add-zsh-hook chpwd __jkv_auto_env
__jkv_auto_env
`)
		}
	case "fish":
		fmt.Print(`function jkv
  switch $argv[1]
    case use u default d
      set -l _jkv_out (command jkv $argv --shell fish)
      set -l _jkv_st $status
      if test -n "$_jkv_out"
        string join \n -- $_jkv_out | source
      end
      return $_jkv_st
    case env e
      if test "$argv[2]" = init
        command jkv $argv
      else
        set -l _jkv_out (command jkv $argv --shell fish)
        set -l _jkv_st $status
        if test -n "$_jkv_out"
          string join \n -- $_jkv_out | source
        end
        return $_jkv_st
      end
    case '*'
      command jkv $argv
  end
end
function __jkv_complete
  set -l words (commandline -opc)
  set -e words[1]
  command jkv __complete $words (commandline -ct)
end
complete --command jkv --no-files --arguments '(__jkv_complete)'
command jkv env --shell fish | source
`)
		if autoEnv {
			fmt.Print(`# jkv auto env: 进入含 .jkvrc 的目录自动应用，离开时恢复默认版本
function __jkv_auto_env --on-variable PWD
  if test "$PWD" = "$JKV_AUTO_LAST_DIR"
    return 0
  end
  if test -f .jkvrc
    command jkv env --shell fish apply 2>/dev/null | source
    set -g JKV_AUTO_LAST_PROJECT 1
  else if test "$JKV_AUTO_LAST_PROJECT" = 1
    command jkv env --shell fish defaults 2>/dev/null | source
    set -g JKV_AUTO_LAST_PROJECT 0
  end
  set -g JKV_AUTO_LAST_DIR "$PWD"
end
__jkv_auto_env
`)
		}
	case "powershell", "pwsh":
		fmt.Printf(`function jkv {
  if ($args[0] -in @('use','u','default','d') -or ($args[0] -in @('env','e') -and $args[1] -ne 'init')) {
    $code = & (Join-Path $env:JKV_DIR 'bin/jkv.exe') @args --shell powershell
    if ($LASTEXITCODE -eq 0) { Invoke-Expression ($code -join "%cn") }
  } else { & (Join-Path $env:JKV_DIR 'bin/jkv.exe') @args }
}
Register-ArgumentCompleter -CommandName jkv -ScriptBlock {
  param($commandName, $wordToComplete, $cursorPosition, $commandAst, $fakeBoundParameters)
  $tokens = @($commandAst.CommandElements | Select-Object -Skip 1 | ForEach-Object { $_.Extent.Text })
  if ($commandAst.Extent.Text.EndsWith(' ')) { $tokens += '' }
  & (Join-Path $env:JKV_DIR 'bin/jkv.exe') __complete @tokens | ForEach-Object {
    [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
  }
}
Invoke-Expression ((& (Join-Path $env:JKV_DIR 'bin/jkv.exe') env --shell powershell) -join "%cn")
`, '`', '`')
		if autoEnv {
			return usageErrorf("powershell 暂不支持 --auto-env；仅 bash、zsh 和 fish 支持")
		}
	default:
		if autoEnv {
			return usageErrorf("%s 暂不支持 --auto-env；仅 bash、zsh 和 fish 支持", shell)
		}
		return usageErrorf("不支持 shell %q", shell)
	}
	return nil
}

func guessedShell() string {
	if runtime.GOOS == "windows" {
		return "powershell"
	}
	s := filepath.Base(os.Getenv("SHELL"))
	if s == "zsh" || s == "fish" {
		return s
	}
	return "bash"
}

func shellInitHint(shell string) string {
	if shell == "powershell" || shell == "pwsh" {
		return `Invoke-Expression ((jkv init powershell) -join [Environment]::NewLine)`
	}
	if shell == "fish" {
		return "jkv init fish | source"
	}
	return fmt.Sprintf(`eval "$(jkv init %s)"`, shell)
}
