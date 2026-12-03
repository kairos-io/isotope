# Look and feel

The **Look & feel** page changes how the dock and the panel look, and how windows move when they open, close, minimize and maximize. It is only on the COSMIC desktop. On Sway, i3 and niri, the page is not in the list. Those desktops have no window animations that this page can change.

Open the page: press [[Super+Escape]], choose **System**, then choose **Look & feel**. In a terminal, use `sengu system look`.

![The Look and feel page: the dock and the panel.](../../cmd/sengu-system/testdata/look-dock.png)

If you open the page on another desktop, it says **Look & feel settings are for the COSMIC desktop.**

The changes apply at once. You do not need to log out or restart. When you change the style, the panel and the dock restart, so they go away for a moment.

## The dock and the panel

### Change the style

The **Style** row shows the style that you use now. A style sets where the dock and the top panel are, and how they look.

1. Click **Change…**.
2. Choose a style.
3. Click **Apply**.

![The list of styles.](../../cmd/sengu-system/testdata/look-style-picker.png)

A style replaces your dock and panel settings. If you changed them by hand, the page asks you to confirm first. Click **Replace** to go on, or **Cancel** to keep your settings. After you change them by hand, the style is **Custom**.

Some styles have no dock, for example **Bottom Panel**. With such a style, the page says **This style has no dock.** in place of **Hide the dock** and **Dock size**.

### Hide the dock

Under **Hide the dock**, choose one:

| Choice | What the dock does |
|---|---|
| **Never** | It always shows. |
| **When a window covers it** | It hides when a window is over it. |
| **Always** | It hides until you move the pointer to the edge of the screen. |

### Dock size

Under **Dock size**, choose **Small**, **Medium** or **Large**. When the dock has another size, set in COSMIC Settings, no size is chosen. The page then says **Set to another size in COSMIC Settings.**

To change the apps in the dock, or the options of the top panel, click **COSMIC Settings…**.

## Window effects

The defaults look like macOS:

- A window grows from its icon in the dock when it opens.
- A window shrinks and fades when it closes.
- A window minimizes into the dock like a genie.
- A window maximizes with a slight spring.
- When you start an app, its dock icon bounces and the pointer is busy until the app's window opens.
- Wobbly windows and magnified dock icons are off.

![The window effects.](../../cmd/sengu-system/testdata/look-effects.png)

Under **Window effects**, click **Turn off** to switch all effects off. Windows then open, close and move with no effect. The settings of the effects stay grey until you click **Turn on**.

Choose each setting with its cards:

| Setting | Choices |
|---|---|
| **Speed** | **Fast**, **Normal**, **Slow** |
| **Open a window** | **Grow from the app icon**, **Fade**, **None** |
| **Close a window** | **Shrink and fade**, **Fade**, **Burn**, **None** |
| **Minimize** | **Genie**, **Scale**, **None** |
| **Maximize** | **Spring**, **Linear** |

### Wobbly windows

Click **Turn on** in the **Wobbly windows** row. A window that you move with the pointer then bends like jelly, and settles when you let it go. Under **Stiffness**, choose **Soft**, **Medium** or **Firm**.

### Magnify the dock icons

Under **Dock**, click **Turn on** in the **Magnify icons** row. The icons under the pointer then grow, and the icons next to them grow less. Under **Magnified size**, choose **Small**, **Medium** or **Large**.

This setting works when the window effects are off too.

### Feedback when an app starts

When you start an app from the dock, the app library or the launcher, the pointer shows a busy cursor until the app's window opens. When you start it from the dock, its icon also bounces. Both stop after 10 seconds if no window opens.

- To stop the busy pointer, click **Turn off** in the **Busy pointer while an app starts** row.
- To stop the bounce, under **Dock**, click **Turn off** in the **Bounce while an app starts** row.

These settings work when the window effects are off too.

### Go back to the defaults

Click **Restore the defaults**. The window effects and the dock icons go back to the settings above. The dock's style, size and hiding do not change.

## Notes

- Your choices are kept in your own settings. Each user has their own.
- You can also change the dock and the panel in COSMIC Settings. Sengu System and COSMIC Settings change the same settings.
