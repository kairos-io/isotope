# Get help

## The shortcut sheet

The shortcut sheet lists the keys of your desktop and the most important commands. To open it, press [[Super+Escape]] and choose **Help**. On Sway, i3 and niri, you can also press [[Super+F1]].

The sheet also shows the address of this guide.

## Help in the terminal

Each command of Sengu has its own help:

| Command | What it shows |
|---|---|
| `sengu help` | All the commands of Sengu. |
| `sengu backup help` | The backup commands. |
| `sengu ext help` | The extension commands. |
| `sengu firewall help` | The firewall commands. |
| `sengu glibc help` | How Sengu runs programs built for glibc. |
| `sengu users help` | The user commands. |

## The terminal

The terminal opens bash with the Sengu prompt. The first line shows the folder, the git branch and the number of changed files. It also shows how long the last command took, when it took 5 seconds or more, and its exit status when it failed. The second line is where you type. The arrow turns red after a command fails. Over SSH and as root, the prompt also shows the user and the computer name.

| To | Do this |
|---|---|
| Find a command that you typed before | Type its first letters, then press [[Up]]. |
| Complete a command, a file or an option | Press [[Tab]]. Upper and lower case do not matter. |
| List files with details | Type `ll`, or `la` to also show hidden files. |
| See the time of each command | Type `history`. |

History is kept for 50,000 commands and is shared between terminals. When you type a command that is not installed, the terminal tells you where to get programs on Sengu.

To change these settings, edit `~/.bashrc`, after its first line. To use the plain bash prompt, put `SENGU_PROMPT=0` before that line. To turn off the git status in the prompt, put `SENGU_PROMPT_GIT=0` after it.

## Find the version

Open Sengu System and choose **About**. The page shows the version of Sengu, the desktop and the image. In a terminal, `sengu` shows the installed version and the latest release.

## When the computer does not start

- If the new system does not start after an update, the computer tries it again, then starts the previous system. If the screen stays frozen, turn the computer off and on. See [Go back to the previous system](rollback.md).
- If the screen stays black, choose an entry with **safe graphics** in the boot menu of the USB stick.
- To see the messages of the start, press D when the screen says **Press D for boot details**. You can also choose the boot menu entry that ends in **(boot details)**. To open the boot menu, hold [[Shift]] or press [[Esc]] while the computer starts.

## Report a problem

Report problems on GitHub:

1. Go to the [issues of Sengu on GitHub](https://github.com/kairos-io/sengu/issues).
2. Search for your problem. Someone can have reported it already.
3. If you do not find it, open a new issue.

Write these in the issue:

- The version of Sengu, the desktop and the image, from the **About** page.
- What you did, what you expected, and what happened.
- The exact text of an error message.
- For an installation that failed, the log that the installer saved.

Do not put passwords, recovery keys or backup passwords in an issue.

## Read more

- The [README of Sengu](https://github.com/kairos-io/sengu#readme) has an overview of the project.
- The [releases](https://github.com/kairos-io/sengu/releases) list what each version changed.
