# Go back to the previous system

Sengu keeps the system that you had before the last update. If something does not work after an update, you can start that system again. Your files, your apps and your settings stay as they are.

## If the new system does not start

If the new system does not start, the computer tries it one more time. If it does not start again, the computer starts the previous system. If the screen stays frozen, turn the computer off and on. You may have to do this two times.

Sengu cannot see a fault that shows only after the system has started, for example Wi-Fi that does not work. In that case, restart into the previous system yourself.

## Restart into the previous system

Only an administrator can do this.

1. Press [[Super+Escape]] and choose **Update**. The **Updates** page of Sengu System opens.
2. Under **Previous system**, click **Restart into the previous system**.
3. Read the message, then confirm.

The computer restarts into the previous system.

You can also use the menu of the update icon in the panel, or a terminal:

```
sengu rollback
```

> This is for the next start only. The start after that uses the new system again.

## Stay on the previous version

To keep the older version, install it:

1. Restart into the previous system, as above. Then open the **Updates** page.
2. Under **Other releases**, find the version that you want.
3. Click **Install**, then restart.

Sengu then stays on that version. It does not offer newer releases until you install the latest release again.

When automatic updates are on, Sengu does not install the version that you left again. It installs the next newer release. See [Install automatic updates](updates.md#install-automatic-updates).

## From the boot menu

The boot menu also has the previous system. Its entry ends in **(fallback)**. Fallback means the previous system. Use it when the desktop does not start and you cannot open Sengu System.

> Do not choose the entry that ends in **state reset (auto)**. It deletes your files.

The boot menu is hidden: the computer starts the system at once. To open it, hold [[Shift]] or press [[Esc]] while the computer starts, before the Sengu logo. After an update that does not start, the menu shows by itself. To show it at every start, see [The boot menu](updates.md#the-boot-menu).

## Tell us what went wrong

If an update broke something, [report the problem](help.md#report-a-problem). Write the version that works and the version that does not. The **About** page of Sengu System shows the version.
