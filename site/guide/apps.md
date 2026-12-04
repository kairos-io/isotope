# Apps

You install apps from Flathub. The system of Sengu is a read-only image, so apps do not go into it. Each app installs for your user only. You do not need a password, and an app update does not need a restart.

Open the page: press [[Super+Escape]] and choose **Install apps**. The **Apps** page of Sengu System opens. It has three tabs: **Browse**, **Installed** and **Updates**.

On COSMIC, you can also use the COSMIC Store.

![The Apps page: categories, Sengu picks and a search field.](../../cmd/sengu-system/testdata/apps-browse.png)

## Find an app

Open the **Browse** tab. Then do one of these:

- Type a name or a word in **Search Flathub**.
- Choose a category, for example **Office** or **Games**.
- Look at **Sengu picks**, the apps that Sengu Welcome offers.

Click an app to see its details.

The details show the developer, the version, the download size and the licence. **Verified** means that Flathub verified the developer. **What it can reach** lists what the app can use outside of its sandbox: your files, the network, the sound, devices. Access to your home folder or to all files shows in amber.

## Install an app

1. Open the details of the app.
2. Click **Install**.

The progress shows on the page. You can close the window: the installation continues. When you open the page again, it shows the progress, and you can still click **Cancel**. If the installation failed while the window was closed, the page tells you.

Sengu does one installation, update or removal at a time. While one runs, the buttons that start another one are not available. An automatic update that is due at that time waits until the next day.

## Open or remove an app

1. Open the **Installed** tab.
2. Click **Open** to start the app, or **Remove…** to remove it.
3. To remove the files that the app saved too, select **Also delete its data**. This choice is off by default.

## Update your apps

Sengu updates your apps automatically each day. The update does not run on a metered connection, or on battery below 30%.

To update now:

1. Open the **Updates** tab.
2. Click **Update all**.

Some updates show under **Needs your OK**. The new version of such an app asks for more than the version you have, for example access to your files or to the network. Automatic updates do not install it. Click **Review…** to see what it asks for. Then click **Update**, or click **Cancel** to keep the version you have.

A running app gets its update when you close it and open it again.

To stop automatic app updates, click **Turn off** next to **Update apps automatically**. You can also use the command `sengu apps auto off`.

## When the page says Installing your apps

Sengu Welcome is still installing the apps that you chose at your first login. The page shows the progress, for example **Installing your apps… (2 of 5)**. When the apps are done, the page opens as usual. You do not need to close Sengu System.

If the page says **Flathub's catalog is not downloaded yet**, open the page again in a minute. Sengu downloads the catalog the first time you open the page.

## When Flathub is not set up

If the page says **Flathub is not set up for this user**, you cannot install or update apps from this page. The apps that you have still open, and you can remove them. The page checks again each time you open it. If this does not change after a restart, [report the problem](help.md#report-a-problem).

## Programs that are not on Flathub

- To add a program to the system itself, such as a driver or a service, use [Extensions](extensions.md).
- To run a program that you downloaded for another Linux system, see [Compatibility](compatibility.md).
