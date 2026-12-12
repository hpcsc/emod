# emod

emod is a language and a CLI for [Event Modeling](https://eventmodeling.org). You write the model of a system in
a `.emod` file. emod checks the model, finds anti-patterns, and draws the model as a diagram.

- Website and docs: <https://emod.saphix.app>
- Viewer in the browser: <https://emod.saphix.app/viewer/>

## Install

```shell
sh <(curl -fsSL https://raw.githubusercontent.com/hpcsc/emod/main/scripts/install.sh)
```

The installer needs `curl`, `jq`, `tar` and `gzip`. It asks for the release channel, the version and the
install directory. The defaults install the latest stable release to `~/.local/bin`. `--channel` and `--dir`
give the answers on the command line.

With Go:

```shell
go install github.com/hpcsc/emod/cmd/emod@latest
```

`emod update` installs the latest release. `emod update --prerelease` installs the latest build of `main`.

## Example

`reservation.emod`:

```emod
emod = 1

model "Hotel Reservation" {
}

screen "ReservationForm" {
}

context "Reservations" {
  aggregate "Reservation" {
    slice "Reserve a Room" {
      shows {
        screen  = ReservationForm
        command = ReserveRoom
      }

      command "ReserveRoom" {
        fields {
          roomId    = required(string)
          guestName = required(string)
        }
      }

      event "RoomReserved" {
        fields {
          roomId    = required(string)
          guestName = required(string)
        }
      }

      flow = <<-FLOW
        command -> event:    ReserveRoom -> RoomReserved
      FLOW
    }

    slice "View Reservations" {
      view "ReservationsView" {
        subscribes = [RoomReserved]

        fields {
          roomId    = required(string)
          guestName = required(string)
        }
      }
    }
  }
}
```

```shell
emod validate reservation.emod                 # check the syntax and the references
emod lint reservation.emod                     # find anti-patterns
emod diagram reservation.emod --format svg     # write reservation.svg
```

[examples/](examples/) has larger models, and a model with a Dynamic Consistency Boundary (DCB).

## Commands

| Command | What it does |
| --- | --- |
| `emod validate` | Checks the syntax and the references of a model |
| `emod lint` | Finds the anti-patterns of Event Modeling in a model |
| `emod fmt` | Formats a model. `--check` changes nothing and fails when the format is wrong |
| `emod diagram` | Draws a model as SVG, Mermaid, ASCII or an event flow |
| `emod export` | Writes a model as JSON or as a CUE schema |
| `emod slices list` | Lists the slices of a model and their patterns |
| `emod slices arrange` | Puts the view slices in an order that reads forward |
| `emod references` | Shows the declaration of a name and each reference to it |
| `emod trace` | Shows what follows from an element. `--upstream` shows what leads to it |
| `emod glossary` | Writes the terms of a model as Markdown or JSON |
| `emod mcp` | Starts an MCP server for agents such as Claude Code |
| `emod lsp` | Starts the language server for editors |
| `emod ai` | Checks the setup of the optional AI features |
| `emod ai specs` | Asks the model for the specs that the slices of a model lack, and prints them as a diff. With `--apply`, it writes them into the file |
| `emod update` | Installs the latest release |

`emod <command> --help` shows the options of a command.

## Docs

| Page | What it tells |
| --- | --- |
| [Getting started](https://emod.saphix.app/docs/) | Install emod, write a first model and run the commands |
| [DSL reference](https://emod.saphix.app/docs/dsl-reference/) | The blocks of a model, their fields, and DCB models |
| [Diagrams](https://emod.saphix.app/docs/diagrams/) | Each diagram format, the event flow, `references` and `trace` |
| [Editor setup](https://emod.saphix.app/docs/editor-setup/) | The language server in VS Code, JetBrains, Neovim, Zed and Helix |
| [Web viewer](https://emod.saphix.app/docs/viewer/) | The viewer in the browser, in `emod diagram --serve`, and in the desktop app |
| [MCP server](https://emod.saphix.app/docs/mcp/) | `emod mcp` in Claude Code, Claude Desktop, Cursor and Zed |
| [AI](https://emod.saphix.app/docs/ai/) | The setup of each AI provider, and what each command sends |

## Development

```shell
go test -tags unit ./...   # unit tests
task build:desktop         # build the desktop app to ./bin/emod-desktop
```

- [docs/architecture.md](docs/architecture.md): the packages, the language pipeline, the renderers and the
  viewer
- [docs/wasm-architecture.md](docs/wasm-architecture.md): the WebAssembly part of the viewer
- [docs/desktop.md](docs/desktop.md): the desktop app, and its macOS app bundle
