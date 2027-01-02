# Source this file after compinit.
_fast_resume_scoring() {
  # Go consumes even -- or -debug as a required path. Hide its leading
  # dash from _arguments without changing what the user typed.
  local -a words=("${words[@]}")
  local i
  for ((i=2; i<CURRENT-1; i++)); do
    case $words[i] in
      --|-|[^-]*) break ;;
      -jd|--jd|-resume|--resume|-requirements|--requirements|-o|--o|-debug|--debug)
        (( ++i ))
        if [[ $words[i] == -* ]]; then
          words[i]=./$words[i]
        fi
        ;;
    esac
  done

  local resume='-resume=[read a resume]:resume:_files'
  local debug='-debug=[write a trace]:trace JSON:_files'
  local -a args
  args=(
    '-q=-[suppress the run summary]::boolean:(true false)'
    '-o=[write the result to a file]:output JSON:_files'
  )
  case ${words[1]:t} in
    score) args+=("$resume" '-jd=[read a job description]:job description:_files') ;;
    extract)
      args+=("$debug")
      # A path starting with a dash is positional only after --.
      if [[ $PREFIX != -* ]] || (( ${words[(I)--]} )); then
        args+=('1:job description:_files')
      fi
      ;;
    check) args+=("$resume" "$debug" '-requirements=[read the extract result]:requirements JSON:_files') ;;
  esac
  # Recognize Go's two-dash spelling so --jd also consumes its file path.
  if (( ${words[(I)--*]} )); then
    local flag
    for flag in "${args[@]}"; do
      [[ $flag == -* ]] && args+=("-$flag")
    done
  fi
  _arguments -S -A '-*' "${args[@]}" '-h[show help]' '-help[show help]' '--help[show help]'
}

compdef _fast_resume_scoring score extract check
