# shellcheck shell=bash
# Portable terminal styling for packaging scripts (macOS bash 3.2+, Linux, CI).
# Respects NO_COLOR, non-TTY stdout, and TERM=dumb. Set FENPOD_INSTALL_FORCE_COLOR=1 to override.

UI_USE_COLOR=0
UI_USE_UNICODE=0

ui_init() {
  UI_USE_COLOR=0
  UI_USE_UNICODE=0
  if [[ -n "${NO_COLOR:-}" ]]; then
    return 0
  fi
  if [[ "${TERM:-}" == "dumb" ]]; then
    return 0
  fi
  if [[ -n "${FENPOD_INSTALL_FORCE_COLOR:-}" && "${FENPOD_INSTALL_FORCE_COLOR}" != "0" ]]; then
    UI_USE_COLOR=1
  elif [[ -t 1 ]]; then
    UI_USE_COLOR=1
  fi
  local lang="${LC_ALL:-${LC_CTYPE:-${LANG:-}}}"
  case "${lang}" in
    *UTF-8*|*utf8*|*UTF8*) UI_USE_UNICODE=1 ;;
  esac
  if [[ "${UI_USE_UNICODE}" -eq 0 ]] && command -v locale >/dev/null 2>&1; then
    if locale 2>/dev/null | grep -qi 'utf-8\|utf8'; then
      UI_USE_UNICODE=1
    fi
  fi
}

ui__c() {
  if [[ "${UI_USE_COLOR}" -eq 0 ]]; then
    return 0
  fi
  printf '\033[%sm' "$1"
}

ui__reset() {
  ui__c 0
}

ui__sym() {
  local kind="$1"
  if [[ "${UI_USE_UNICODE}" -eq 1 ]]; then
    case "${kind}" in
      ok) printf '✓' ;;
      warn) printf '!' ;;
      err) printf '✗' ;;
      step) printf '▸' ;;
      bullet) printf '•' ;;
      *) printf '-' ;;
    esac
  else
    case "${kind}" in
      ok) printf '[OK]' ;;
      warn) printf '[!!]' ;;
      err) printf '[ERR]' ;;
      step) printf '>' ;;
      bullet) printf '*' ;;
      *) printf '-' ;;
    esac
  fi
}

ui_blank() {
  printf '\n'
}

ui_rule() {
  if [[ "${UI_USE_COLOR}" -eq 1 ]]; then
    ui__c 2
    printf '%s\n' '────────────────────────────────────────────────────────────────'
    ui__reset
  else
    printf '%s\n' '----------------------------------------------------------------'
  fi
}

ui_banner() {
  local title="${1:-Fenpod}"
  local subtitle="${2:-}"
  ui_blank
  if [[ "${UI_USE_COLOR}" -eq 1 ]]; then
    ui__c 1
    printf '%s\n' "${title}"
    ui__reset
    if [[ -n "${subtitle}" ]]; then
      ui__c 2
      printf '%s\n' "${subtitle}"
      ui__reset
    fi
    ui__c 36
    printf '%s\n' '╭──────────────────────────────────────────────────────────────╮'
    ui__reset
  else
    printf '%s\n' "${title}"
    [[ -n "${subtitle}" ]] && printf '%s\n' "${subtitle}"
    printf '%s\n' '================================================================'
  fi
}

ui_section() {
  local title="$1"
  ui_blank
  if [[ "${UI_USE_COLOR}" -eq 1 ]]; then
    ui__c 1
    ui__sym step
    ui__reset
    printf ' '
    ui__c 35
    printf '%s\n' "${title}"
    ui__reset
  else
    printf '%s %s\n' "$(ui__sym step)" "${title}"
  fi
}

ui_step() {
  local msg="$1"
  if [[ "${UI_USE_COLOR}" -eq 1 ]]; then
    ui__c 36
    ui__sym step
    ui__reset
    printf ' %s\n' "${msg}"
  else
    printf '%s %s\n' "$(ui__sym step)" "${msg}"
  fi
}

ui_ok() {
  local msg="$1"
  if [[ "${UI_USE_COLOR}" -eq 1 ]]; then
    ui__c 32
    ui__sym ok
    ui__reset
    printf ' %s\n' "${msg}"
  else
    printf '%s %s\n' "$(ui__sym ok)" "${msg}"
  fi
}

ui_warn() {
  local msg="$1"
  if [[ "${UI_USE_COLOR}" -eq 1 ]]; then
    ui__c 33
    ui__sym warn
    ui__reset
    printf ' %s\n' "${msg}" >&2
  else
    printf '%s %s\n' "$(ui__sym warn)" "${msg}" >&2
  fi
}

ui_err() {
  local msg="$1"
  if [[ "${UI_USE_COLOR}" -eq 1 ]]; then
    ui__c 31
    ui__sym err
    ui__reset
    printf ' %s\n' "${msg}" >&2
  else
    printf '%s %s\n' "$(ui__sym err)" "${msg}" >&2
  fi
}

ui_info() {
  local msg="$1"
  if [[ "${UI_USE_COLOR}" -eq 1 ]]; then
    ui__c 2
    ui__sym bullet
    ui__reset
    printf ' %s\n' "${msg}"
  else
    printf '%s %s\n' "$(ui__sym bullet)" "${msg}"
  fi
}

ui_kv() {
  local key="$1"
  local value="$2"
  if [[ "${UI_USE_COLOR}" -eq 1 ]]; then
    ui__c 2
    printf '  %s: ' "${key}"
    ui__reset
    printf '%s\n' "${value}"
  else
    printf '  %s: %s\n' "${key}" "${value}"
  fi
}

ui_box_begin() {
  local title="${1:-}"
  if [[ "${UI_USE_COLOR}" -eq 1 ]]; then
    ui__c 36
    printf '╭─ %s\n' "${title}"
    ui__reset
  elif [[ -n "${title}" ]]; then
    printf '%s\n' "${title}"
  fi
}

ui_box_line() {
  local msg="$1"
  if [[ "${UI_USE_COLOR}" -eq 1 ]]; then
    ui__c 2
    printf '│ %s\n' "${msg}"
    ui__reset
  else
    printf '  %s\n' "${msg}"
  fi
}

ui_box_end() {
  if [[ "${UI_USE_COLOR}" -eq 1 ]]; then
    ui__c 36
    printf '╰──────────────────────────────────────────────────────────────\n'
    ui__reset
  fi
}

ui_done() {
  local title="${1:-Installation complete}"
  ui_blank
  ui_rule
  if [[ "${UI_USE_COLOR}" -eq 1 ]]; then
    ui__c 32
    ui__sym ok
    ui__reset
    printf ' %s\n' "${title}"
  else
    printf '%s %s\n' "$(ui__sym ok)" "${title}"
  fi
}

ui_next_steps() {
  local line
  ui_blank
  ui_section "Next steps"
  while [[ $# -gt 0 ]]; do
    line="$1"
    shift
    if [[ "${UI_USE_COLOR}" -eq 1 ]]; then
      ui__c 36
      printf '    $ '
      ui__reset
      printf '%s\n' "${line}"
    else
      printf '    %s\n' "${line}"
    fi
  done
}
