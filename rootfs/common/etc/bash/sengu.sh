# Sengu's defaults for interactive bash: the prompt, history, colours,
# completion and a few aliases. /etc/bash.bashrc (Hadron) sources every
# /etc/bash/*.sh for interactive shells; login shells reach it through
# /etc/profile.d/00-bashrc.sh, and terminals (non-login shells, which this
# bash does not give /etc/bash.bashrc) through ~/.bashrc, which
# /usr/share/user-tmpfiles.d/sengu-bash.conf copies from /etc/skel when a
# user has none.
#
# Everything here can be changed in ~/.bashrc, after the line that sources
# /etc/bash.bashrc. SENGU_PROMPT=0 there (or in the environment) keeps
# bash's own prompt; SENGU_PROMPT_GIT=0 turns off the git status (it runs
# `git status` in every prompt inside a repository).

[[ $- == *i* ]] || return 0
[[ -n ${_SENGU_BASH:-} ]] && return 0
_SENGU_BASH=1

# --- Shell options ------------------------------------------------------
shopt -s checkwinsize   # follow the terminal's size after each command
shopt -s globstar       # ** matches across folders
shopt -s autocd         # a folder name alone changes into it
shopt -s cdspell dirspell   # fix small typos in cd and in completed folders
shopt -s cmdhist histappend # one history line per command, appended
shopt -s no_empty_cmd_completion

# --- History ------------------------------------------------------------
# /etc/profile sets 1000; keep much more, without duplicates or lines that
# start with a space, with the time of each command (`history`).
HISTSIZE=50000
HISTFILESIZE=100000
HISTCONTROL=ignoreboth:erasedups
HISTTIMEFORMAT='%F %T  '
HISTIGNORE='ls:ll:la:cd:pwd:exit:clear:history'

# --- Colours and pagers -------------------------------------------------
# The ANSI colours come from the terminal's theme, which is Sengu's palette
# in foot, st and COSMIC Terminal.
if command -v dircolors >/dev/null 2>&1; then
    eval "$(dircolors -b)"
fi
if ls --group-directories-first -d / >/dev/null 2>&1; then
    alias ls='ls --color=auto --group-directories-first'
else
    alias ls='ls --color=auto'
fi
alias ll='ls -lh'
alias la='ls -lAh'
alias l='ls -CF'
alias grep='grep --color=auto'
alias egrep='grep -E --color=auto'
alias fgrep='grep -F --color=auto'
alias diff='diff --color=auto'
ip -color=auto -V >/dev/null 2>&1 && alias ip='ip -color=auto'
alias ..='cd ..'
alias ...='cd ../..'
if command -v less >/dev/null 2>&1; then
    export PAGER=less
    # Colours, quit when it fits on one screen, case-insensitive search.
    export LESS='-R -F -i -M'
    # Bold and underline in man pages and --help as colours.
    export LESS_TERMCAP_md=$'\e[1;36m' LESS_TERMCAP_me=$'\e[0m'
    export LESS_TERMCAP_us=$'\e[4;33m' LESS_TERMCAP_ue=$'\e[0m'
    export LESS_TERMCAP_so=$'\e[7m' LESS_TERMCAP_se=$'\e[0m'
    export GROFF_NO_SGR=1
fi

# --- A command that is not here -----------------------------------------
# Where programs come from on Sengu, instead of bash's bare message.
command_not_found_handle() {
    printf 'bash: %s: command not found\n' "$1" >&2
    if [[ -t 2 && -z ${_SENGU_CNF_SHOWN:-} ]]; then
        _SENGU_CNF_SHOWN=1
        printf '\e[2m%s\n%s\n%s\e[0m\n' \
            '  Apps: Sengu System > Apps, or `flatpak install flathub NAME`.' \
            '  System tools: `sengu ext` lists the system extensions.' \
            '  Anything else: a Distrobox box, e.g. `sengu glibc enter`.' >&2
    fi
    return 127
}

# --- The prompt -----------------------------------------------------------
# Two lines: where you are (the folder, the git branch and changes, how long
# the last command took when it was long, its exit status when it failed),
# then the arrow you type after. user@host shows only over SSH, as root or
# in a container. On the Linux console, which has few glyphs, the marks are
# ASCII.
[[ ${SENGU_PROMPT:-1} == 0 ]] && return 0

if [[ $TERM == linux ]]; then
    _sengu_arrow='>' _sengu_dirty='*' _sengu_fail='x'
else
    _sengu_arrow='❯' _sengu_dirty='●' _sengu_fail='✗'
fi

_sengu_where=
if [[ -n ${SSH_CONNECTION:-} || $EUID == 0 || -e /run/.containerenv || -e /.dockerenv || -n ${CONTAINER_ID:-} ]]; then
    _sengu_where=1
fi

# What the prompt shows is kept in variables that PS1 only names: bash
# expands PS1 once more after PROMPT_COMMAND, so a folder or branch called
# $(...) put into PS1 itself would run as a command.
_sengu_dir() {   # the folder, with ~ for home, its last three parts when deep
    local p=${PWD/#$HOME/\~} IFS=/
    local -a parts
    read -r -a parts <<< "$p"
    if (( ${#parts[@]} > 4 )); then
        p="…/${parts[*]: -3}"
    fi
    _sp_dir=$p
}

# The git branch (or short commit), found without running git outside a
# repository, then the number of changed files.
_sengu_git() {
    _sp_branch= _sp_dirty=
    local d=$PWD head gd
    while [[ -n $d && ! -e $d/.git ]]; do d=${d%/*}; done
    [[ -e $d/.git ]] || return 0   # d is empty at /: then "/.git"
    gd=$d/.git
    if [[ -f $gd ]]; then   # a worktree or submodule: "gitdir: PATH"
        read -r _ gd < "$gd"
        [[ $gd == /* ]] || gd=$d/$gd
    fi
    [[ -r $gd/HEAD ]] || return 0
    read -r head < "$gd/HEAD"
    if [[ $head == "ref: refs/heads/"* ]]; then
        _sp_branch=${head#ref: refs/heads/}
    else
        _sp_branch=${head:0:7}
    fi
    if [[ ${SENGU_PROMPT_GIT:-1} != 0 ]] && command -v git >/dev/null 2>&1; then
        local n
        n=$(git --no-optional-locks status --porcelain 2>/dev/null | wc -l)
        (( n > 0 )) && _sp_dirty="$_sengu_dirty$n"
    fi
}

_sengu_prompt() {
    local status=$?
    history -a; history -n
    _sp_took=
    if [[ -n ${_sengu_t0:-} ]]; then
        local s=$(( EPOCHSECONDS - _sengu_t0 ))
        if (( s >= 3600 )); then _sp_took="took $((s / 3600))h$((s % 3600 / 60))m"
        elif (( s >= 60 )); then _sp_took="took $((s / 60))m$((s % 60))s"
        elif (( s >= 5 )); then _sp_took="took ${s}s"; fi
    fi
    unset _sengu_t0
    _sp_status=
    (( status != 0 )) && _sp_status="$_sengu_fail $status"
    _sengu_dir
    _sengu_git
    local p=
    [[ -n ${_sengu_shown:-} ]] && p='\n'
    _sengu_shown=1
    if [[ -n $_sengu_where ]]; then
        if (( EUID == 0 )); then p+='\[\e[1;31m\]\u@\h\[\e[0m\]  '
        else p+='\[\e[32m\]\u@\h\[\e[0m\]  '; fi
    fi
    p+='\[\e[1m\]${_sp_dir}\[\e[0m\]'
    [[ -n $_sp_branch ]] && p+=' \[\e[35m\]${_sp_branch}\[\e[0m\]'
    [[ -n $_sp_dirty ]] && p+=' \[\e[33m\]${_sp_dirty}\[\e[0m\]'
    [[ -n $_sp_took ]] && p+='  \[\e[90m\]${_sp_took}\[\e[0m\]'
    [[ -n $_sp_status ]] && p+='  \[\e[31m\]${_sp_status}\[\e[0m\]'
    p+='\n'
    if (( status != 0 )); then p+='\[\e[91m\]'; else p+='\[\e[93m\]'; fi
    if (( EUID == 0 )); then p+='#'; else p+='${_sengu_arrow}'; fi
    PS1="$p"'\[\e[0m\] '
    return $status
}

# The start of each command: PS0 is expanded just before a command runs,
# in this shell, so an arithmetic index records the time and prints nothing.
PS0='${_sengu_nil[(_sengu_t0=EPOCHSECONDS)*0]}'
PS2='\[\e[90m\]…\[\e[0m\] '
# Keep what /etc/bash.bashrc put first (the terminal title) and run first.
PROMPT_COMMAND=(_sengu_prompt "${PROMPT_COMMAND[@]}")
