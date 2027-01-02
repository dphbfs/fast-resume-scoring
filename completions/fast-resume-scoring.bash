# Source this file to enable completion for the three CLI commands.
_fast_resume_scoring() {
  local i cword=0 rest=${COMP_LINE-}
  local flags='-q -o' flag
  local -a words=()
  COMPREPLY=()

  # Readline can split a path at "=" or ":". Rejoin adjacent pieces so
  # "-o= -debug" and "-o=-debug" stay distinct.
  for ((i=0; i<=COMP_CWORD; i++)); do
    if (( i > 0 )) && [[ -z $rest || $rest == [[:space:]]* ]]; then
      ((cword+=1))
    fi
    words[cword]+=${COMP_WORDS[i]}
    rest=${rest#*"${COMP_WORDS[i]}"}
  done
  local cur=${words[cword]}

  # Go stops parsing flags at -- or the first positional argument.
  for ((i=1; i<cword; i++)); do
    case ${words[i]} in
      --|-) return 0 ;;
      -jd|--jd|-resume|--resume|-requirements|--requirements|-o|--o|-debug|--debug)
        ((i+=1))
        ((i >= cword)) && return 0
        ;;
      -*) ;;
      *) return 0 ;;
    esac
  done
  # Keep -q=false from completing to a file starting with "false".
  # Readline may replace only the part after the equals sign.
  if [[ $cur == -q=* || $cur == --q=* ]]; then
    local prefix= text=${2-${cur#*=}}
    [[ $text == *=* ]] && prefix=${text%%=*}=
    for flag in true false True False TRUE FALSE 1 0; do
      [[ $prefix$flag == "$text"* ]] && COMPREPLY+=("$prefix$flag")
    done
    return 0
  fi
  case "${words[0]##*/}" in
    score) flags="$flags -jd -resume" ;;
    check) flags="$flags -requirements -resume -debug" ;;
    extract)
      [[ $cur == -* ]] || return 0
      flags="$flags -debug"
      ;;
  esac
  # Go also accepts two dashes. Offer those names after the second dash.
  if [[ $cur == --* ]]; then
    for flag in $flags; do flags="$flags -$flag"; done
  fi
  for flag in $flags -h -help --help; do
    [[ $flag == "$cur"* ]] && COMPREPLY+=("$flag")
  done
  return 0
}

complete -o default -F _fast_resume_scoring score extract check
