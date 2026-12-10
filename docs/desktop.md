# Desktop app

The viewer also runs as a native window, with no browser and no local server:

```bash
task build:desktop   # assembles the frontend, generates bindings, builds
./bin/emod-desktop
```

It renders the same diagrams the browser viewer does, from the same frontend
files, but reaches the Go pipeline directly instead of through WebAssembly.
Building it needs a C toolchain — it is the only binary here that links CGO —
and on Linux the GTK4 and WebKitGTK development packages.

**The source panel** checks what is typed into it as it goes. Once typing
pauses, the panel's text runs through the same lex, parse, validate and lint
chain `emod validate` runs, and the badge and the diagnostics panel list what
that reports — the same messages under the same rule names, at the same
severities and lines. Source that parses redraws the diagram where it is,
keeping pan, zoom, dragged nodes and whatever the visibility panel hides. Source
that does not parse leaves the last diagram on screen, dimmed and marked out of
date, until it parses again. A gutter beside the text marks each line that
carries a diagnostic, coloured for the most severe one there: red for an error,
dark yellow for a warning, blue for info. The panel scrolls a long line sideways
rather than wrapping it, so each gutter entry stays level with its line. The
text is coloured as an editor running `emod lsp` colours it: HCL's keywords,
names, strings, numbers and comments, and the name of each screen, context,
aggregate, command, event and view in a colour of its own. Selecting, copying,
pasting and undo work as in any text field.
Clicking a diagnostic opens the data panel if it is collapsed and puts the
source panel's caret at the line and column the diagnostic names, scrolled into
view; a diagnostic that applies to the whole file says so in the list and
leaves the caret where it is. With the caret on a line that carries
diagnostics, a line under the text shows each of them, most severe first. A
change made on the diagram — adding, deleting or renaming an element,
editing its fields, reordering slices, or drawing, repointing or deleting an
arrow — is written into the source panel, and Save writes it. Dragging a block
onto another slice moves it there, in the diagram and in the source; a slice
takes any number of screens, side by side in its top band, and the event a
translation nests moves only with its translation. The change is applied to the source
the diagram was drawn from, so comments, invariants, specs and the other text
the diagram does not show stay where they are. A file not in the `emod fmt`
layout takes that layout on its first diagram edit, and the bar along the
bottom says so, with the number of comments that layout dropped.
**Render** stays below the panel and redraws at once. When the diagram and the
panel both hold edits the other does not show — a diagram edit made while the
panel holds text that has not been drawn, or text typed while a diagram edit is
being written — a notice over the diagram says that the two disagree and offers
Keep diagram edits and Keep source edits. Keep diagram edits writes every
diagram edit into the source the diagram was drawn from, in place of the
panel's text; Keep source edits redraws the diagram from the panel, and Render
does the same. Until one is chosen, a pause in typing lists the panel's
diagnostics without redrawing, Save writes the panel as it is, and the window
counts the diagram edits as unsaved. The browser viewer and `emod diagram --serve` share
the frontend and behave the same way, except that the diagram `emod diagram --serve`
opens with has no source in the panel, so its diagram edits reach only Export.

**File ▸ Open** (⌘O on macOS, Ctrl+O on Linux and Windows) opens a model through the
operating system's own file picker, filtered to `.emod` and `.json`. The chosen
file renders straight away — no paste, no Render click — and the window takes
the file's name while the bar along the bottom shows its full path. A file that
will not parse cleanly still opens: the diagram shows what it can and the
diagnostics panel lists the same errors `emod validate` reports. A file that
cannot be read at all says why and leaves the model already on screen alone.

**Dragging a file onto the window** opens it exactly as choosing it through the
picker does, from where it lives on disk: the window takes its name, the bar
along the bottom shows its real path, and Save writes back there with no dialog.
Release it anywhere in the window — an overlay says where it will land while a
file is over it. A file whose name ends in neither extension reports `Only .emod
and .json files are supported` and leaves the model on screen. Several files at
once open the first `.emod` or `.json` among them, and the window names that one.
A drop over unsaved changes goes through the same question every other way of
replacing the model does. The browser viewer takes drops too, but reads them
through the browser's own file reader, which yields contents and never a
location — which is why it can only ever offer a model back as a download.

**File ▸ Open Recent** lists the models opened most recently, newest first and
at most ten, and choosing one opens it exactly as the picker does: the window
takes its name, the bar shows its path, and Save writes back to it with no
dialog. A model opened again moves to the top rather than appearing twice, a
model saved to a new location joins the list, and two files that share a name
are told apart by their directory. The list is kept between runs as
`recent-files.json` in the platform's own per-user configuration directory —
`~/Library/Application Support/emod` on macOS, `~/.config/emod` on Linux,
`%AppData%\emod` on Windows. An entry whose file is no longer there says so
when chosen and leaves the list; one the filesystem refuses for any other
reason says why and stays. **Clear Menu**, at the bottom of the list, empties
it.

**File ▸ Save** (⌘S, Ctrl+S) writes the model back to the file it was opened
from — that exact path, no dialog — and confirms in the bar along the bottom.
With no file open, and for **File ▸ Save As** (⇧⌘S, Ctrl+Shift+S), the operating
system's save dialog asks where, and the file chosen becomes the target every
later Save writes to. What Save writes is the source in the panel, so a file
opened and saved with nothing edited is unchanged byte for byte, line endings
included. A write the filesystem refuses — a read-only file, a directory that
may not be written into — says why and leaves what is on disk untouched.

Save and Export answer different questions. Export writes the model
re-serialised from the diagram alone, in the `emod fmt` layout and without the
invariants, specs and other text the diagram does not show; Save writes the
text in the source panel, where every diagram edit has already been written.

**Unsaved changes** are what the source panel holds that the file behind it does
not — Save writes the panel, so editing the panel is what raises the marker and
a successful save is what clears it. Editing the panel back to exactly the text
the file arrived with clears it too, line endings included. Source pasted into
an empty window counts as unsaved until it has been written somewhere. macOS
shows the marker as a dot in the window's close button; elsewhere the window's
name carries a `*`.

Closing the window, quitting, and opening another model each ask before they
discard anything: **Save** writes the open file and then goes ahead, **Discard**
goes ahead and leaves the file on disk untouched, and **Cancel** does nothing at
all. A save the filesystem refuses, and one whose location dialog is cancelled,
both leave the model where it was. With nothing unsaved, none of the three asks.
This confirmation is a native three-button dialog, which macOS and Linux show as
written; Windows is not there yet.

**A change another program makes to the open file** reaches the window with no
click. The app checks the open file once a second. When another program writes
the file and the window holds nothing unsaved, the window reloads it: the panel
takes the new text, the viewer draws the diagram again in place with the pan,
the zoom and every dragged node kept, and the bar along the bottom says that the
file was reloaded. A file that no longer parses keeps the last diagram on
screen, marked out of date. When the window holds unsaved changes, a question
asks which version to keep. **Keep My Version** keeps the window's edits, and
the next Save writes them over the other program's change. **Reload from Disk**
discards the edits and shows the file as it is on disk. The app's own saves
reload nothing, because the window compares the bytes on disk with the bytes it
last read from the file or wrote to it. When the open file is moved or deleted,
the bar says so and the model stays on screen. The window is then the only copy
of the model, so it counts as unsaved, and Save asks where to keep it instead of
writing it back to where it was. A file that comes back to its path ends this.
The app does not follow a renamed file to its new name: it reports the rename as
it reports a delete. The browser viewer and `emod diagram --serve` do not watch
their file, because neither knows where the file it shows is on disk.

The framework version is pinned in `go.mod`, which carries both the library
requirement and a `tool` directive for the `wails3` CLI, so the two cannot
drift and neither is resolved from `PATH`. Run the CLI as `go tool wails3`.

**Packaging it as a macOS app** wraps that binary in a double-clickable bundle:

```bash
task package:desktop   # builds, then assembles ./bin/emod.app
open ./bin/emod.app
```

`bin/emod.app` is a normal macOS application. It carries the emod name and icon
in Finder, the Dock and the app switcher, and it runs on a Mac with no Go
toolchain, no Node and no emod CLI: the frontend is compiled into the binary and
the only libraries it links are the ones macOS itself ships. Copy it to
`/Applications`, or anywhere else, and it keeps working — nothing in it points
back at the directory it was built in.

**A copy that arrives through a browser needs one step before it will open.**
The app is not signed with an Apple Developer certificate and is not notarized,
which is a deliberate trade — see §7.3 of
[docs/proposals/emod-desktop-proposal.md](proposals/emod-desktop-proposal.md).
Gatekeeper only
asks about files carrying `com.apple.quarantine`, which is an attribute the
browser attaches to what it downloads and which a bundle you built yourself
never has. So a locally built `emod.app` opens with no ceremony, and a
downloaded one is refused on its first launch. Either of these clears it:

- Open **System Settings ▸ Privacy & Security**, find the message naming emod,
  and press **Open Anyway**.
- Or strip the attribute directly:
  ```bash
  xattr -dr com.apple.quarantine /Applications/emod.app
  ```

You do this once for a copy you have downloaded, not on every launch — after it,
that copy opens like any other application. Downloading a later build gives you
a new copy, which arrives quarantined in its turn.

**Double-clicking a `.emod` file opens it in emod.** The bundle declares the
`.emod` type as its own, so Finder draws models with the app's document icon and
opens them here. If emod is already running the model opens in the window that is
already there, rather than starting a second copy — and if that window holds
unsaved edits, it asks the same Save, Discard or Cancel question every other way
of replacing the model asks. Launching the app on its own still opens empty.

macOS learns this from the bundle, and only once it has seen the bundle: move
`emod.app` to your Applications folder, or open it once from wherever you built
it. A bundle that has sat unopened in `bin/` is not registered, and
double-clicking a model will not find it. To check that it has been:

```bash
mdls -name kMDItemContentType yourmodel.emod
```

Once emod is registered that reports `au.pnguyen.emod.model`. Before it, models
are an anonymous `dyn.…` type belonging to no application.

**emod offers itself for `.json` files without taking them over.** It appears in
Finder's **Open With** menu for a `.json` file, below whatever already opens
them, and the default is left exactly as it was — a machine where `.json` opens
in an editor keeps opening it there. To send one file to emod instead, use
**Get Info** on it and choose emod under **Open With**; the **Change All** button
beside it does the same for every `.json` on the machine, which is a bigger
change than it looks.

The association is macOS-only today. The Linux and Windows builds are still to
come, and neither registers a file type yet.

What it does not do yet: no installer, and no prebuilt download, so it has to
be built from source.
