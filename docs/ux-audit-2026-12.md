# UX/UI audit: Android app and web client

Date: 2026-12-30. State examined: app v0.3.1 and server v0.3.2 (code finished, release pending). **No code was changed for this audit.** Implementation starts only after the owner approves the roadmap (section H).

Direction from the owner (2026-12-30): the web client follows web conventions, Android follows Android conventions, both have to make sense to their own users, the code stays clean and separated, and the design is decided here as one consistent system. This replaces the rule of 2026-10-12 (desktop-style menus everywhere, no bottom sheets). Colours, type, icons and the general look stay as they are.

## Contents

- [A. Verdict](#a-verdict)
- [B. The design system in one page](#b-the-design-system-in-one-page)
- [C. User journeys, now and proposed](#c-user-journeys-now-and-proposed)
- [D. Findings](#d-findings)
- [E. Screen by screen](#e-screen-by-screen)
- [F. Responsive design](#f-responsive-design)
- [G. Consistency, web behaviour and the server's part](#g-consistency-web-behaviour-and-the-servers-part)
- [H. Roadmap](#h-roadmap)
- [I. How the code is separated](#i-how-the-code-is-separated)
- [J. Method, limits and sources](#j-method-limits-and-sources)

## A. Verdict

**The product does a lot, and does it reliably. It explains and guides too little.** The look is calm and consistent, the words are plain, and the engine underneath recovers from most problems by itself. But the interface often doesn't say so, and it uses one phone-shaped layout for everything from a small phone to an ultrawide monitor.

### What already works well (keep it)

- Three clear places: Downloads, Files, Media. People don't have to learn torrent terms to use them.
- Lists appear at once from the last visit and then refresh.
- One position per video across devices, and "Continue watching".
- Files on a computer: click, Ctrl and Shift, double-click, drag, F2, Del, Ctrl+C, X and V all behave like a desktop file manager.
- Settings: a topic list on phones, a sidebar with the page beside it on wide screens. It is the one screen that already adapts properly.
- The player, on phones and on computers.
- Large system text: at 175 % nothing overflowed on Downloads, Files and Settings.
- Speed: 5,000 videos and 300 finished downloads stay smooth (longest pause 94 ms on a mid-range laptop).

### The five biggest problems

| # | Problem | Finding |
|---|---|---|
| 1 | **When the server can't be reached, Downloads says nothing.** The old numbers stay on screen as if they were live. | S-01 |
| 2 | **A failed download can't be retried from where it failed.** Its menu offers "Pause". | D-01 |
| 3 | **The web client isn't a website yet.** One address for everything, Back leaves the site or changes a page you can't see, refresh loses your place. | N-01, N-02 |
| 4 | **Touch users can't do what mouse users can.** No selecting several files, and "Cut" and "Copy" lead nowhere because there is no way to paste. | F-01, F-02 |
| 5 | **One layout for all sizes.** On a small phone the "Add a download" panel takes 72 % of the usable screen; on an ultrawide monitor the app uses 35 % of the width. | D-05, R-01, R-02 |

![Phone today: the add panel fills the screen; the current folder is not visible in the path; a dense mouse-style menu](ux-audit/now-phone.jpg)
*Phone today. Left: one download visible on a 360 × 640 screen. Middle: this is the folder "Season 1", but the path stops at "River Stories". Right: menu rows 34 px high.*

![Web today: a full-width message bar covers the list, and the link that failed is gone](ux-audit/now-web-message.jpg)
*Web today. Adding a link failed: the bar is 1,336 px wide and covers the list, and the typed link has already been cleared.*

## B. The design system in one page

These rules decide every screen. A new screen that follows them needs no further discussion.

### The same on both platforms

1. **Same places, same names, same order:** Downloads, Files, Media, (Discover,) Settings. (Order decided by the owner: Media comes after the file manager.)
2. **Same words for the same state:** Downloading, Waiting, Getting details, Paused, Needs attention, Finished, Sharing. Never an internal word.
3. **Click or tap opens the obvious thing.** A finished video plays, a finished file opens, a running download shows its details, a folder opens. (Files on a computer keeps click = select, double-click = open.)
4. **Every problem has a sentence and a button.** What happened, in plain words, and the one action that helps. The technical text is one step away, under Details.
5. **Every list has the same anatomy:** summary line, filters, rows, selection bar. Row: icon, name, one status line, at most two visible actions, ⋮ for the rest.
6. **Undo instead of asking** where undo is possible (move, clear finished). **Ask** only where something is lost for good (delete files, remove a person).
7. **Success is shown where it happens.** A new download appears in the list; that is the message.

### Different on purpose

| | Web | Android |
|---|---|---|
| Moving around | Header with links; every page has its own address; Back, Forward and refresh work | Bottom bar on phones, navigation rail on tablets; the system Back goes up, then to Downloads, then leaves |
| Adding | A field that is always there; paste or drop anywhere on the page | **+ Add** button that opens a bottom sheet; Share and magnet links open the same sheet |
| More actions | Compact menu on right-click or ⋮, with shortcuts | Bottom sheet with 48 dp rows |
| Selecting | Click, Ctrl, Shift, checkboxes on hover | Long press starts selecting; the top bar turns into the actions |
| Details | Panel on the right | Own page on phones, second pane on tablets |
| Messages | Small, bottom left, at most 400 px | Snackbar above the bottom bar |
| While you are away | Tab title shows progress; browser notifications only if switched on | Notification for downloads to this phone, and when a server download finishes while the app is running |
| Dialogs | Centred, at most 560 px | Bottom sheet for choices, dialog for confirmations |

Why a header and not a sidebar on the web: there are only four or five places, so a sidebar would take 200 px for little gain. The left column is used for what changes per page instead: filters in Downloads, topics in Settings (which already works this way).

### Messages: five kinds, five places

| Kind | Example | Where |
|---|---|---|
| The whole app is affected | Server can't be reached, signed out | Strip under the header, stays until solved |
| State of an operation | 43 %, waiting, trying again in 2 min | On the row itself, never a pop-up |
| Something worked | Moved, copied, cleared | Nothing if the result is visible; else a small message, 4 s, with Undo where possible |
| Information | New version available | On the page it belongs to |
| Something needs you | Site wants a sign-in, Drive not connected | On the row or next to the button, stays, with the action |

### The proposed screens

![Web, Downloads: filters on the left, compact rows with visible actions, details on the right](ux-audit/new-web-downloads.jpg)
*Web, Downloads.*

![Web, Files: path, search, a table that sorts, and a bar for the selection](ux-audit/new-web-files.jpg)
*Web, Files.*

![Android phone: Downloads, the Add sheet, and selecting files](ux-audit/new-android.jpg)
*Android phone: Downloads, adding, and selecting files.*

![Tablet: navigation rail, list and details side by side](ux-audit/new-tablet.jpg)
*Tablet.*

![Media: folder by folder, and everything in a folder plays in order](ux-audit/new-media.jpg)
*Media, web and phone.*

They are sketches of layout and behaviour. The real screens keep the existing icons, type and colours.

## C. User journeys, now and proposed

Counted in clicks or taps, from the screen where the need arises.

| Journey | Now | Proposed |
|---|---|---|
| **Add a link (web)** | Paste link → Download → (video) choose → Download. **2–3** | Ctrl+V anywhere → Enter → (video) Download. **2–3**, and the link stays if it fails |
| **Share a video to the app (Android)** | Share → GetALoad → Download → options → Download. **4** | Share → GetALoad → sheet with the options → Download. **3** |
| **Watch a finished download** | ⋮ → Play. **2** (tapping the row does nothing) | Tap the row. **1** |
| **Retry a failed download** | ⋮ → Pause → ⋮ → Resume. **4**, and nobody would guess it | Retry. **1** |
| **Find a finished file** | Files → look through folders by eye | Show in Files. **1** |
| **Clear 10 finished downloads** | 10 × (⋮ → Remove… → Remove). **30** | Clear finished. **1**, with Undo |
| **Delete 5 files (phone)** | 5 × (long press → Delete → Delete). **15** | Long press, tap 4, Delete, Delete. **7** |
| **Copy a file into another folder (phone)** | Not possible: there is no Paste | Long press → Copy to… → folder → Copy here. **4 and up** |
| **Skip files of a torrent** | Only through the command line or API | Open the download → untick. **2** |
| **Come back to a page (web)** | Refresh or a bookmark always opens Downloads | The same page opens |
| **Sign in (web)** | Name → click the PIN field → 4 digits → Sign in | Name → 4 digits. The field has the cursor, the fourth digit signs in |

Safety steps that stay: confirming a permanent delete, comparing the server's certificate, and pressing Download after another app shared a link (so no app can start a download by itself).

## D. Findings

Size: S = small and local, M = one screen or feature, L = several parts. "Verified" says how it was checked: **run** = seen in the running product, **code** = read in the source.

### Navigation

**N-01 · Critical · Web · L · The web client has a single address**
- **Now:** every page is `/`. Back from Downloads leaves the site, refresh always opens Downloads, nothing can be bookmarked or opened in a new tab. (run)
- **Problem:** the browser's most-used buttons don't do what they do everywhere else, and people lose their place.
- **Change:** real addresses: `/downloads`, `/media`, `/files/Series/Season 1`, `/settings/player`, `/discover/movie/…`. Back and Forward follow them, folders included. Navigation items are real links (middle-click works).
- **Benefit:** predictable, shareable within the household, survives refresh.
- **Where:** `main.dart` (`_tab`), `files.dart` (`_stack`), `settings_screen.dart` (`_topic`), Discover's pushed pages. Flutter's own Router, no package. The server needs nothing: it already answers unknown paths with the web client.

**N-02 · Critical · Both · S · Back acts on a page you can't see**
- **Now:** open Files → Series → River Stories, switch to Downloads, press Back: nothing visible happens, but Files has moved up to "Series". (run)
- **Problem:** Back seems dead and silently changes another page. On Android, Back from Media or Settings closes the app. (code)
- **Change:** only the visible page handles Back. Order on Android: folder up → Downloads → leave the app.
- **Benefit:** Back is trustworthy, as Android's navigation principles expect.
- **Where:** `PopScope` in `files.dart`, `Home` in `main.dart`.

**N-03 · High · Web · M · The top right shows a server, not the person**
- **Now:** the menu shows "127.0.0.1" with "Add server…". The web client belongs to the server that serves it, and other servers refuse it unless they list its address (`server.cors`). Who is signed in is shown only under Settings, Your devices. (run, code)
- **Problem:** in a household with separate people, nobody sees whose files these are, signing out is hidden, and "Add server…" is a dead end.
- **Change:** web: the person's name with Your devices, Settings and Sign out; no server switcher, no "Another server", no "Remove this server from the app". Android keeps the switcher and adds the person's initial.
- **Benefit:** clear identity on shared computers.
- **Where:** `main.dart`, `pair.dart`, `server_screen.dart`.

**N-04 · Medium · Android · S · The current folder isn't visible in the path**
- **Now:** in Series › River Stories › Season 1 the path shows "Home › Series › River Stories". The current folder is scrolled off to the right. (run) The current folder is also drawn grey, like something disabled.
- **Change:** scroll to the end, shorten the start ("… › River Stories › Season 1"), current folder in bold.
- **Where:** `_crumbs` in `files.dart`.

### Downloads

**D-01 · Critical · Both · S · A failed download can't be retried directly**
- **Now:** its menu offers "Pause", the two download orders and "Remove…". Only Pause followed by Resume starts it again. The server retries temporary failures by itself (after 30 s, 2 min and 10 min), but the screen only says "Failed". (run, code)
- **Problem:** the most important moment for help offers the wrong one, and hides that help is already on its way.
- **Change:** a visible **Retry** on the row. While an automatic retry is planned: "The site is busy (503). Trying again in 2 min." with **Retry now**. No Pause and no download order for failed ones.
- **Benefit:** four guesses become one obvious click.
- **Where:** `_jobMenu`, `_tile` in `jobs.dart`; the server adds the time of the next try to the job (small, additive).

![Web today: the menu of a failed download](ux-audit/now-web-failed.jpg)

**D-02 · Critical · Both · S · A link that fails is thrown away**
- **Now:** the field is cleared even when adding failed, and a bar says "Added 0 of 1. 1 failed: unsupported source…". (run)
- **Change:** keep the links that failed, put the reason under the field, stay silent on success (the download appears in the list).
- **Where:** `_addLinks`, `_send` in `add.dart`.

**D-03 · High · Both · M · Clicking a download does nothing**
- **Now:** the whole card looks like something you can open, but only ⋮ reacts. (run)
- **Change:** rule 3: finished → play or open; running, waiting or failed → details. "Play" and "Show in Files" are visible on finished ones.
- **Where:** `_tile` in `jobs.dart`.

**D-04 · High · Both · M · There are no details, and torrents can't be managed**
- **Now:** errors are cut after two lines. Choosing files inside a torrent, trackers and the queue order exist on the server but nowhere in the clients, although managing torrents is one of the product's goals. (code)
- **Change:** a details view: full message, source with Copy, dates, folder, and for torrents Files (untick to skip), Peers and Trackers.
- **Benefit:** the menu shrinks to the few things people really do.
- **Where:** new view; `/v1/jobs/{id}/files`, `/files/{index}/priority`, `/trackers`, `/priority` exist.

**D-05 · High · Both · M · "Add a download" pushes the downloads away**
- **Now:** on 360 × 640 the panel takes 72 % of the usable height. On touch screens it says "Drop .torrent files anywhere here", which nobody can do there. (run)
- **Change:** web: one line (field, Torrent file…, Download); dropping keeps working on the whole page and shows itself while dragging. Android: **+ Add** and a sheet.
- **Where:** `AddPanel` in `add.dart`.

**D-06 · High · Both · M · The list only grows**
- **Now:** active, waiting, failed and finished downloads are one list. No filter, no totals, no way to clear finished ones together. (run)
- **Change:** summary ("4 active · 25.5 MB/s · 924 GB free"), filters All / Active / Waiting / Needs attention / Finished with numbers, **Clear finished** (removes the entries, never the files) and Pause all.
- **Where:** `jobs.dart`. The server's existing calls are enough; one call to clear several is optional.

**D-07 · High · Both · S · The same link twice downloads twice, silently**
- **Now:** adding the same web link twice creates two downloads. A known torrent is recognised by the server, but the app still says "Added". (run, code)
- **Change:** "This is already in your downloads" with Show, and Download again.
- **Where:** `add.dart` compares with the list it already has; the server's answer for known torrents is used.

**D-08 · High · Both · M · Errors speak to developers**
- **Now:** examples: "ERROR: [example] demo: Sign in to confirm you're not a bot. Use --cookies-from-browser…", "server answered 503", "the gdrive provider is switched off", "Is this origin in server.cors?". (run)
- **Change:** one table that turns known errors into a sentence and an action: *This site wants you to be signed in* → Sign in to the site; *Google Drive isn't connected* → Connect; *Not enough space* → Show storage. Unknown errors: "That didn't work" with the original text under Details.
- **Where:** one shared file used by both clients. Later the server can send an error code instead of only text.

**D-09 · Medium · Both · S · Some states look or sound wrong**
- **Now:** a waiting download shows a moving bar, as if it were working. "Metadata" is an internal word. There is no remaining time, although it was planned. (run)
- **Change:** no bar while waiting ("Waiting for a free slot"), "Getting details", "about 5 min left".
- **Where:** `_tile` in `jobs.dart`.

**D-10 · Medium · Both · S · You have to look to know**
- **Now:** nothing outside the page shows that downloads are running or finished. The tab title is always "GetALoad". (run)
- **Change:** a number on Downloads in the navigation; web tab title "43 % · 4 downloads"; Android notification, see A-02.

### Files

**F-01 · High · Android and touch · M · You can't select several files**
- **Now:** a long press opens a menu for one file, and the selection is gone afterwards. (run, code)
- **Change:** long press starts selecting, further taps add, the top bar offers Download, Move, Delete and ⋮. This is how file apps on Android work.
- **Where:** `select.dart`, `files.dart`, `library.dart`.

**F-02 · High · Android and touch · S · Cut and Copy are dead ends**
- **Now:** the app says "Garden walk.mp4 cut. Paste in any folder.", but Paste exists only on right-click and Ctrl+V. (run)
- **Change:** touch gets **Move to…** and **Copy to…** with the folder picker; Cut, Copy and Paste stay for mouse and keyboard, where cut files are also shown paler.
- **Where:** `_menu` in `files.dart`; `pickFolder` exists.

**F-03 · High · Both · M · No sorting, no search, no dates**
- **Now:** always by name. The list view shows the size under the name and no date, although the server sends one. (run)
- **Change:** web: a table with Name, Size and Modified, sorted by clicking the heading, plus "Search this folder". Android: a sort menu and the same search. Newest first is one tap away, which matters after downloading.
- **Where:** `files.dart`.

**F-04 · Medium · Both · S · Long names can't be told apart**
- **Now:** "Lecture recording - Introduction to …" appears twice, identical, without a hint on hover. (run)
- **Change:** shorten in the middle so the end stays readable ("Lecture reco… (part 2 of 12).mp4"), full name on hover, list view as the web's default for new users.
- **Where:** `_gridTile` in `files.dart`.

**F-05 · Medium · Both · M · Deleting is final, moving can't be undone**
- **Now:** confirmation, then gone. (code)
- **Change:** Undo for moving and renaming now. A trash on the server later (kept 7 days, emptied earlier when space is low).
- **Trade-off:** a trash uses disk space on small servers, so it stays last on the roadmap.

### Media and player

**M-01 · High · Both · M · Media doesn't work in folders, and a series doesn't play through**
- **Now:** one long list of file names, newest first, music and videos mixed. (run) Playing in sequence exists, with gaps: the order is purely alphabetical, so "Episode 10" comes before "Episode 2"; it stops at the end of a folder, so Season 2 doesn't follow Season 1; and a finished episode leaves Continue watching without offering the next one. (code)
- **Change (owner's idea, 2026-12-30):** Media shows what can be played **folder by folder**, and everything in a folder plays one after another.
  - One entry per folder with media, with a play button that starts where you are. Opening it shows its files in order.
  - Numbers count as numbers: 1, 2, 10.
  - Folders that differ only by a number (Season 1, Season 2, Disc 1, Disc 2) form one entry and play through. Other folders end where they end, so one film never starts another by itself.
  - At the end of a file the player shows "Up next: Episode 4" for a few seconds, with Play now and Stop. The existing setting still switches this off.
  - Continue watching offers the next episode after a finished one, on every device.
  - Watched files keep a tick instead of being forgotten.
  - Filter Videos / Music, search across all folders, several columns on wide screens.
- **Media appears once there is something to play**, like Discover appears with add-ons.
- **Limits:** the length of a video is only known after it was opened once, so other rows show the size. Preview pictures come later, since the server has to make them. No ratings, posters or descriptions from the internet: that is a different product.
- **Where:** `library.dart`, the playlist in `media.dart`, the end of a file in `player.dart`, watch positions in `watch.dart`. The server's list of media is enough.

**M-02 · Low · Both · S · Small things in the player and options**
- "Stats for nerds" takes a place in the phone's top bar and shortens the title: move it into Playback.
- Subtitle languages in the video options are codes ("en", "hi"): use names; the function exists.
- "Best" and "1080p" with the same size are the same choice: show one.
- **Where:** `player.dart`, `video_options.dart`.

### Server state

**S-01 · Critical · Both · S · A lost connection is invisible**
- **Now:** 14 seconds after the server was gone, Downloads showed no word about it, with the old progress on screen. The error is only shown when there is no list at all. (run, code)
- **Problem:** people believe their downloads are running, or stuck, and can't tell which.
- **Change:** after 5 s a strip: "Can't reach your server. Trying again… Last update 14:02." Progress turns grey, buttons that need the server are off. "Connected again" disappears by itself. One connection state for the whole app instead of one per screen.
- **Note:** say that the server carries on: "Downloads on the server continue without you."
- **Where:** `_error` in `jobs.dart`, shared state in `api.dart`.

**S-02 · Medium · Both · S · "On the server" and "on this phone" are easy to mix up**
- **Now:** "Download" means to the server in one place and to the phone in another. In Media and Files the same icon is used for the phone. (run, code)
- **Change:** *Download* is always what the server does. *Save to this phone* and *Save to this computer* are what the device does, with their own icon.

**S-03 · Medium · Both · S · Speed limits are missing**
- **Now:** the guide says "Settings → Speed limits", but there is no such page. The server supports it. (code)
- **Change:** add it to Settings, Network, for devices with server control.
- **Where:** `server_screen.dart`; `/v1/limits` exists.

**S-04 · Medium · Both · S · Storage is a footnote**
- **Now:** "924.6 GiB free" in small print in Files. When space runs out, downloads wait with "waiting for disk space: needs 812 MiB, 300 MiB free". (run, code)
- **Change:** show it in the summary of Downloads and Files; under 10 % free in the warning colour, with a way to the largest files. Use GB like the rest of the world.

### Messages and access

**M-03 · High · Web · S · Messages are phone messages**
- **Now:** a black bar across the whole window for every small thing, also for "Added". About 70 places in the code show one. (run, code)
- **Change:** the table in section B: at most 400 px, bottom left, 4 seconds, longer while the mouse is on it. Most successes need none. Errors stay where they happened.
- **Where:** one shared message function replaces the direct calls.

**T-01 · High · Android and touch · S · Menus are too small for fingers**
- **Now:** menu rows are 34 px high. Android recommends at least 48. Delete sits right under Copy to Google Drive. (run)
- **Change:** bottom sheet with 48 dp rows on touch; the compact menu stays for the mouse.
- **Where:** `showContextMenu` in `ui.dart` decides once for all screens.

**T-02 · High · Web · S · The sign-in card is one big field for screen readers**
- **Now:** the browser sees a single 448 × 376 px input called "127.0.0.1 Who is signing in? PIN". A password manager can't recognise it. (run)
- **Change:** name, text and field as separate elements; check the other cards the same way.
- **Where:** `pair.dart`.

**T-03 · Medium · Web · S · Keyboard**
- **Now:** Tab works, but the focus is a faint grey. Shortcuts exist only if you find them in menus. (run)
- **Change:** a clear indigo focus ring, `/` for search, `?` for a list of shortcuts.

**T-04 · Medium · Web · S · Text can't be copied**
- **Now:** error texts, names and links in lists can't be selected; the browser's own right-click menu is off everywhere, also on empty space. (code)
- **Change:** selectable text in details, messages and errors; our own menu only on items that have one, the browser's menu elsewhere.

### Android only

**A-01 · High · Android · L · Saving to the phone stops when the app closes**
- **Now:** the download runs inside the app, without a notification and without resuming. (code; noted as a known limit in `phone.dart`)
- **Change:** Android's own mechanism for long transfers started by the user, with a progress notification, pause and resume.
- **Where:** `phone.dart` and a small native part.

**A-02 · Medium · Android · M · Nothing tells you it's done**
- **Now:** no notification at all; planned from the start. (code)
- **Change:** "Mountain Light is ready" when a server download finishes while the app is running, and for everything saved to the phone. Tapping it plays or opens the file. The permission is asked for when it is first useful, not at the start. Pushing messages while the app is closed stays out, as decided on 2026-10-11.

**A-03 · Medium · Android · M · Typing the server address**
- **Now:** the first screen asks for an address such as `https://203.0.113.5:8080`, typed on a phone, and shows the old port as the example (new servers use 5623). (run)
- **Change:** scan a QR code, shown by `sudo getaload connect` and by the web client under Your devices, Add a phone. It carries the address and the certificate, so nothing has to be compared by eye. Typing stays possible.
- **Trade-off:** needs the camera permission, asked for only when scanning.

### Layout

**R-01 · High · Both · M · Two layouts for every kind of screen**
- **Now:** below 840 px the phone layout, above it the website header; only the width counts. A tablet held upright gets a stretched phone. A phone held sideways gets the desktop header and shows one download. (run)
- **Change:** the size classes in section F, by width and height.
- **Where:** three separate checks for 840 in `main.dart`, `discover.dart`, `viewer.dart`.

![Today: a tablet held upright, and a phone held sideways](ux-audit/now-tablet-landscape.jpg)

**R-02 · High · Web · M · One column, 1,200 px, for everything**
- **Now:** on 3,440 px the app uses 35 % of the width. A download row spreads four short facts over 1,100 px. (run)
- **Change:** the space is used for filters and details, not for wider rows. Limits per kind of content, see section F.
- **Where:** `main.dart`.

![Today: ultrawide monitor](ux-audit/now-ultrawide.jpg)

**R-03 · Medium · Both · S · Dialogs ignore the screen**
- **Now:** the same centred dialog everywhere; on 360 × 640 the video options need scrolling and wrap one choice per line. The folder picker has a fixed size of 400 × 360. (run, code)
- **Change:** sheet on small screens, dialog on others; heights from the space there is.

### Checked, and not a problem

- Grey folders: the deliberate GNOME look.
- The floating "Continue" button repeats the first card of Continue watching. It is a decision from October and useful in long lists: keep it on phones, drop it on the web, where the row is always in view.
- The page that covers the web client while the server updates itself: decided on 2026-12-27, happens rarely, explains itself. Keep.

## E. Screen by screen

| Screen | Keep | Change | Add | Remove |
|---|---|---|---|---|
| **Sign in** | Names to choose from, 4-digit PIN | Cursor in the PIN field, signs in on the fourth digit | QR code (Android) | "Another server" (web) |
| **Downloads** | Rows with icon, name, progress | Click opens; Retry; plain errors | Summary, filters, details, Clear finished, time left | Big add panel, download order in the menu (moves to details) |
| **Add** | Several links at once, asking for video options, remembered choices | Web: one line. Android: sheet | "Already in your downloads" | "Drop here" text on touch screens |
| **Media** (after Files) | Continue watching, search | Folder by folder, plays in order through all seasons | Next episode, ticks, Videos / Music | Floating button (web) |
| **Files** | Selection, shortcuts, dragging, archives as folders | Path, table on the web, selection bar | Sorting, search, dates, Copy to…, Undo | Cut and Copy on touch |
| **Player** | Everything important | Stats into Playback | – | – |
| **Discover** | Rows of posters, sources in plain words | Own address per title (web), size classes | – | – |
| **Settings** | Topics, sidebar, wording | "Downloads" mixes this device and the server: say which is which | Speed limits, keyboard shortcuts | "Remove this server" (web) |

## F. Responsive design

### Size classes

The five widths Android and Material use, plus one rule for height. They describe the **window**, not the device.

| Class | Width | Typical |
|---|---|---|
| Compact | under 600 | Phones, small browser windows |
| Medium | 600–839 | Tablets upright, foldables open, half a laptop screen |
| Expanded | 840–1199 | Tablets sideways, small laptops |
| Large | 1200–1599 | Laptops, monitors |
| Extra large | 1600 and up | Large and ultrawide monitors |
| *Low* | *height under 480* | *Phones held sideways: always the rail, never header and bottom bar* |

### Behaviour matrix

| | Compact | Medium | Expanded | Large | Extra large |
|---|---|---|---|---|---|
| **Navigation, web** | Small header, bottom bar | Header with links | Header with links | Header with links | Header with links |
| **Navigation, Android** | Bottom bar | Rail | Rail | Rail | Rail |
| **Downloads** | List; details as a page | List; details as a page | List + details | Filters + list + details | Same, wider details |
| **Filters** | Chips | Chips | Chips | Left column with numbers | Left column |
| **Files** | List, 2 lines per row | List with size and date | Table | Table | Table, more columns, grid fills the width |
| **Media** | One column | Two columns | Three | Four | As many as fit |
| **Settings** | Topics, then page | Topics + page | Topics + page | Topics + page | Topics + page |
| **Choices** | Bottom sheet | Dialog | Dialog | Dialog | Dialog |
| **More actions** | Touch: sheet. Mouse: menu | same | same | same | same |
| **Content width** | Full | Full | Full | List up to 900, details 360 | Up to 1600 in total; reading text up to 720 |

### Per device

| Device | Today | Needs |
|---|---|---|
| **Small phones** (360 × 640) | Usable, but Downloads shows one entry; dialogs scroll | D-05, T-01, R-03 |
| **Large phones** (412 × 915) | Good base; actions sit at the top, far from the thumb | + Add at the bottom, F-01 |
| **Phones sideways** | Desktop header takes 64 of 412 px | Rail, R-01 |
| **Foldables open** (673 × 841) | Stretched phone; the change of size itself works without losing the page | Rail and two columns |
| **Android tablets** | Upright: stretched phone. Sideways: a website | Rail, list and details |
| **Mobile browsers** | The app's phone layout, usable; Back is the main problem | N-01, N-02, T-01 |
| **Tablet browsers** | Upright: stretched phone. Sideways: fine, large empty areas | Header from 600 px, two panes |
| **Laptops** (1366 × 768) | Four downloads visible | One-line add, compact rows: about eight |
| **Large and ultrawide** | 35–62 % of the width used | Filters and details use the space |

### Flutter implementation

| Found | Where | Recommendation |
|---|---|---|
| The number 840 in three files, 560 and 480 in shared parts | `main`, `discover`, `viewer`, `ui` | One `WindowSize.of(context)` from `MediaQuery.sizeOf`, with width and height |
| One maximum width around the whole app | `main.dart` | Limits per page |
| Settings measures its own space with `LayoutBuilder` | `settings_screen.dart` | Right as it is; use the same way inside panes |
| All pages stay alive in an `IndexedStack` | `main.dart` | Keep (it preserves scroll positions), but hidden pages must not handle Back (N-02) and should stop asking the server |
| Fixed heights: 112 (Continue watching), 230 (Discover rows), 124 (grid tiles) | `library`, `discover`, `files` | Derive from the text size; 124 is tight at 175 % |
| Folder picker 400 × 360 | `files.dart` | Limits instead of fixed sizes |
| Menus, sheets, dialogs and messages created in many places | about 70 messages, 12 files | Four shared functions that adapt by themselves |

No responsive package is needed: `MediaQuery.sizeOf`, `LayoutBuilder`, `NavigationRail` and `NavigationBar` cover all of it. Nothing overflowed in any size tested.

## G. Consistency, web behaviour and the server's part

### Between the platforms

| Should be the same, and isn't yet | Should be different, and isn't yet |
|---|---|
| The word "Download" (S-02) | Menus (T-01) |
| What Files can do with touch and mouse (F-01, F-02) | Messages (M-03) |
| Choosing the sound track (web since v0.3.1, in the app already) | Adding (D-05) |
| Leaving a page and coming back (N-01, N-02) | Navigation on tablets (R-01) |

Switching devices works well for watching (same position everywhere) and for downloads (same list). It doesn't for what you were looking at: that is fine, a shared "current folder" would surprise more than help.

### Is it a proper web page?

| Expected in a browser | Today |
|---|---|
| Addresses, Back, Forward, refresh, new tab | No (N-01) |
| Right-click, shortcuts, several files, dragging | Yes, in Files; missing in Downloads |
| Dropping files onto the page | Yes |
| Hints on hover | On buttons yes, on shortened names no (F-04) |
| Selecting and copying text | No (T-04) |
| Saving a file | Yes, the browser does it itself |
| Links to other sites in a new tab | Yes |
| Password manager | No (T-02); a 4-digit PIN rarely needs one |
| First visit | 2.9 MB, then from the cache |

### Where the server shapes the experience

| Behaviour | Effect | Recommendation |
|---|---|---|
| Retries failed downloads by itself | Good, but invisible | Send the time of the next try (D-01) |
| Errors as text | Clients have to guess the meaning | Later: a short code beside the text (D-08) |
| Known torrents are recognised, web links are not | Double downloads | The client checks; no change needed (D-07) |
| Refuses Drive copies when Drive isn't connected | Technical answer | The client knows the state beforehand: offer Connect |
| Sends live progress once a second, only for running ones | Works well | Keep |
| Keeps downloading when nobody is connected | A real strength | Say so (S-01) |
| Has file selection, priorities, trackers and limits | Unused | Show them (D-04, S-03) |

Only two small additions to the server are needed for the whole plan except the last phase: the time of the next try, and the QR code in `connect`.

## H. Roadmap

Ordered so that nothing is built twice. Each phase can be released on its own.

**Phase 0: Quick repairs (S each, in the existing screens)**
S-01 lost connection · the order Downloads, Files, Media, Settings · natural order when playing a folder (1, 2, 10) · D-01 Retry (without the planned time) · D-02 keep the link · N-02 Back · F-02 Move to… and Copy to… on touch · D-07 already added · D-09 states and time left · M-03 message size · N-04 path · sign-in cursor and T-02 · T-01 menu height on touch.
*Result: the critical points are gone, without a redesign.*

**Phase 1: Foundation (L)**
The separation in section I · size classes (R-01) · addresses for the web (N-01) · shared messages, menus, sheets and error sentences (M-03, T-01, D-08, R-03) · rail on tablets · person menu (N-03).
*Everything after this builds on it. Little to see, except Back, addresses and tablets.*

**Phase 2: Downloads (M)**
New list, filters, summary, Clear finished (D-03, D-05, D-06, D-10) · details with torrent files, peers and trackers (D-04) · Add sheet and Share on Android · time of the next try from the server.

**Phase 3: Files (M)**
Table, sorting, search, dates (F-03, F-04) · selecting on touch (F-01) · Undo (F-05, first part) · S-02 words · S-04 storage.

**Phase 4: Media (M)**
Folder by folder, playing in order through a series, next episode, ticks (M-01) · M-02. It reuses the lists of phase 3.

**Phase 5: Android (L)**
Saving to the phone in the background (A-01) · notifications (A-02) · QR code (A-03).

**Phase 6: Refinement (S)**
Speed limits (S-03) · keyboard help and focus (T-03, T-04) · preview pictures and a trash on the server, if still wanted.

| Priority | Findings |
|---|---|
| Critical | N-01, N-02, D-01, D-02, S-01 |
| High | N-03, D-03, D-04, D-05, D-06, D-07, D-08, F-01, F-02, F-03, M-01, M-03, T-01, T-02, A-01, R-01, R-02 |
| Medium | N-04, D-09, D-10, F-04, F-05, S-02, S-03, S-04, T-03, T-04, A-02, A-03, R-03 |
| Low | M-02 |

**Dependencies:** phase 2 and 3 need phase 1. D-04 before D-06's right-hand panel. A-02 needs the notification permission that A-01 introduces. F-01 before removing Cut and Copy from touch menus.

## I. How the code is separated

Today most screens hold everything: `files.dart` (733 lines) asks the server, keeps the state, decides what a mouse or finger does, and draws both. 35 platform checks are spread over 17 files.

**Three questions, each answered in one place:**

| Question | Answered by | Decides |
|---|---|---|
| Which product is this? | `web/` or `android/`, chosen once in `main.dart` | Navigation, addresses, adding, notifications |
| How much space is there? | `WindowSize.of(context)` | Columns, panes, rail or bar |
| Finger or mouse? | The shared menu, sheet and row | Sizes, long press or right-click |

```
lib/
  core/       server, transport, settings, watch positions, error sentences     (no widgets)
  state/      downloads, files, media, session, connection                      (no widgets, tested alone)
  shared/     colours, icons, rows, player, viewers, message, menu, dialog      (used by both)
  web/        header, addresses, Downloads, Files, Media as web pages
  android/    bottom bar and rail, Downloads, Files, Media as app screens, sheets, notifications
  main.dart   picks web or android, once
```

Rules that keep it that way:

1. `web/` and `android/` never use each other. What both need moves to `shared/` or `state/`.
2. No platform checks outside `main.dart`, `core/` and the shared menu, sheet and message. A small test searches for them.
3. Screens draw and pass on clicks. They don't talk to the server.
4. A feature is written once in `state/` with its test, then shown twice.
5. Settings, player, viewers and dialog contents stay shared: they already work on both, and copying them would only add work.
6. No new package: Flutter's `ChangeNotifier` and Router are enough.

Moving there step by step: first take the state out of Downloads and Files without any visible change (the existing tests must stay green), then build the new screens on it, one per phase. There is never a half-converted app in a release.

The browser on a phone uses `web/` in its compact form: it is still a web page, with addresses and Back, but with finger-sized rows and sheets from `shared/`.

## J. Method, limits and sources

**How it was checked.** The source of every screen was read (the client has 9,872 lines), together with the parts of the server it uses; helpers such as subtitle parsing and parts of the player only in passing. The finished web client ran against a real server with invented content and downloads in every state, in Chrome with throwaway profiles, on ten window sizes: 360 × 640, 412 × 915, 915 × 412, 673 × 841, 800 × 1280, 1280 × 800, 800 × 600, 1366 × 768, 1920 × 1080 and 3440 × 1440, with mouse, touch and keyboard. Click counts come from those runs and from the code.

**Limits, so nothing is claimed that wasn't seen:**

- The **Android app itself did not run**: there is no emulator on this computer. It shares its screens with the web client, which was tested in Android mode; what only exists on Android (Back leaving the app, saving to the phone, notifications, Share) was judged from the code.
- **No real users** were observed. Click counts and conventions stand in for that. Two or three household members trying phase 0 would tell more than another review.
- **Other products** were studied through search results on their own help pages and on platform guidelines. Their pages couldn't be opened from this computer because its connection was down, so there are no screenshots of them here, and no claims about details the results didn't confirm.
- Screen readers were checked through what the browser exposes, not by listening to one.

**Which patterns come from where**

| Pattern | Seen in | Used for |
|---|---|---|
| Views Downloading, Completed, Active; buttons above the list, tabs below it; Clear completed items keeps the files | [Synology Download Station](https://kb.synology.com/en-global/DSM/help/DownloadStation/download_manage?version=6) | D-04, D-06 |
| Skipping files and priorities per file of a torrent | [Synology Download Station](https://kb.synology.com/en-global/DSM/help/DownloadStation/download_manage?version=6) | D-04 |
| Filter by state, also in the mobile app | [Synology DS get](https://kb.synology.com/en-au/DSM/help/DSget/Android?version=7) | D-06 |
| New Transfer → paste → start, then Go to File | [put.io](https://help.put.io/en/articles/726124-how-do-i-make-put-io-fetch-a-torrent-for-me-right-now) | D-03, "Show in Files" |
| Progress in the toolbar icon, recent downloads one click away, instead of a bar at the bottom | [Chrome, reported by Neowin](https://www.neowin.net/news/google-chrome-downloads-bar-to-be-replaced-by-animated-toolbar-button-and-flyout/) | D-10, M-03 |
| Long press to select on the phone, Shift and Ctrl on the computer | [Google Drive help forum](https://support.google.com/drive/thread/457272371/how-can-i-select-multiple-files-in-my-google-drive-and-delete-them-all-at-once?hl=en) | F-01 |
| Trash with a time limit | [Files by Google](https://support.google.com/files/answer/10607740?hl=en) | F-05 |
| Home with Continue Watching, Next Up, Recently Added | [Jellyfin](https://mediaclients.wiki/jellyfin/initialsettings/) | M-01 |

**Rules used**

- [Android window size classes](https://developer.android.com/develop/ui/views/layout/use-window-size-classes) and [Material breakpoints](https://m3.material.io/foundations/layout/applying-layout): 600, 840, 1200, 1600; height 480.
- [Material navigation rail](https://m3.material.io/components/navigation-rail/guidelines) and [navigation bar](https://m3.material.io/components/navigation-bar/guidelines): bar on compact, rail from expanded, never both, no bar on desktops.
- [Material breakpoints](https://m3.material.io/foundations/layout/applying-layout): bottom sheets for actions on compact, menus on larger sizes.
- [Android navigation principles](https://developer.android.com/guide/navigation/principles): one fixed first screen, which is also the last before leaving.
- [Android accessibility](https://developer.android.com/guide/topics/ui/accessibility/apps): touch targets of 48 dp.
- [Material snackbar](https://m3.material.io/components/snackbar/guidelines) and [Carbon notifications](https://carbondesignsystem.com/patterns/notification-pattern): short, one action, not across the window, inline where the problem is.
- [Android user-initiated data transfer](https://developer.android.com/develop/background-work/background-tasks/uidt): for long downloads the user starts.
- [Flutter, adaptive design](https://docs.flutter.dev/ui/adaptive-responsive/best-practices) and [navigation](https://docs.flutter.dev/ui/navigation): window size instead of device or orientation; Router for apps that need the address bar.
- [WCAG 2.2](https://www.w3.org/TR/WCAG22/): status messages, visible focus, target size.
