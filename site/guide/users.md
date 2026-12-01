# Users

The **Users** page adds and removes the people who use the computer. It also changes passwords and who is an administrator, and adds your fingerprints.

Open the page: press [[Super+Escape]], choose **System**, then choose **Users**.

Only an administrator can add, remove or change other users. Every user can change their own password.

> On COSMIC, change users here, not in COSMIC Settings. Sengu keeps the users that you change on this page after a restart.

## Add a user

1. Click **Add user…**.
2. Type the **Name** to log in with. Use lowercase letters, digits, `-` and `_`, and start with a letter or `_`.
3. Optional: type the **Full name**.
4. Type the **Password** two times.
5. Optional: select **Administrator** to let the user change the system and the other users.
6. Click **Add**.

In a terminal, use `sengu users add`. Type `sengu users help` for all the commands.

## Change a password

1. Click **Change password** next to the user.
2. To change your own password, type your **Current password** first.
3. Type the **New password** two times.
4. Click **Change password**.

## Make a user an administrator

Click **Make administrator** next to the user. To take it back, click **Remove administrator**, then **Remove from administrators**.

An administrator can install updates, change the system, and add and remove users. Keep at least one administrator.

## Remove a user

1. Click **⋯** next to the user, then **Remove…**.
2. To keep the files of the user on the disk, select **Keep the home folder**.
3. Click **Remove** and the name of the user.

The user can no longer log in.

## Sign in with a fingerprint

With a fingerprint reader, your finger can unlock the screen. It can also approve `sudo` and administrator prompts. Logging in still asks for your password, because your password also unlocks your keyring.

The **Fingerprints** section is at the bottom of the **Users** page. It shows only your own fingerprints.

1. If the section says **Fingerprint sign-in is not installed**, click **Install the fingerprint extension**. Only an administrator can install it. See [Extensions](extensions.md).
2. Click **Add a fingerprint…**.
3. Select a finger, then click **Next**.
4. Type your password in **Confirm it is you**, then click **OK**.
5. Touch the reader again and again until the scans are done.

To remove a finger, click **Remove…** next to it, then **Remove**.

On sway and i3, type any key and press [[Enter]] on the lock screen, then touch the reader. Your password still unlocks the screen at once. On COSMIC, touch the reader first. The password field comes after 10 seconds.

## Your keyring and SSH keys

Your keyring keeps saved passwords for apps, for example browsers and network shares. Your login password unlocks it when you log in.

Your keyring also unlocks your SSH keys. Every desktop starts an SSH agent for you, so `ssh` and `git` find your keys in `~/.ssh` without more steps.

1. Use a key that has a passphrase, for example from `ssh-keygen`. Keep the `.pub` file next to the key.
2. Connect with `ssh`. The first time, the **Unlock private key** window opens.
3. Type the passphrase of the key.
4. Select **Automatically unlock this key whenever I’m logged in**, then click **Unlock**.

After that, logging in unlocks the key. `ssh-add -l` shows the keys that the agent holds.

To use another agent, set `SSH_AUTH_SOCK` in `~/.profile`. Sengu then leaves it as it is. Over SSH, Sengu sets no agent: use agent forwarding (`ssh -A`) from your own computer.

If an administrator changes your password on the **Users** page, your keyring keeps the old password. At the next login, a window asks for the old password once, to unlock the keyring.
