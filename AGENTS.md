# Remote Data Drive (RDD) — Plano de Desenvolvimento

> Documento vivo. Toda decisão, descoberta, comando ou convenção importante do
> projeto deve ser registrada aqui para evitar redescoberta. Atualize sempre que
> algo relevante mudar.

## 1. Visão do produto

**Remote Data Drive (RDD)**, marca **Anducore**, é um software para conectar
contas de armazenamento remoto (rede local ou nuvem) e expô-las ao sistema
operacional como unidades de armazenamento nativas.

Dois modos de montagem:

| Modo | Descrição |
|---|---|
| **Unidade compartilhada** (por usuário) | Montagem na sessão do usuário, como letra de unidade mapeada (Windows), volume em `/Volumes` (macOS) ou ponto de montagem (Linux). Sem privilégio de administrador na maioria dos casos. |
| **Disco local** (sistema) | Montagem feita por um serviço de sistema, visível para **todos os usuários** da máquina e comportando-se como disco local real (listado como "Local Disk", não "Network Drive"). Requer instalação de serviço/driver. |

Referência de mercado: **RaiDrive**. Não copiar! (ver §6).

### Provedores-alvo

- **Rede/protocolos:** SMB/CIFS (compartilhamento Windows), FTP, FTPS, SFTP,
  WebDAV, NFS*, S3 (e compatíveis: MinIO, Wasabi, Backblaze B2)
- **Nuvem:** OneDrive, SharePoint, Google Drive, Mega, Dropbox, Box, pCloud,
  Proton Drive*, Amazon Drive*
- *(\*) = via backend rclone, confirmar suporte antes de prometer.*

## 2. Decisões tomadas

| Data | Decisão | Motivo |
|---|---|---|
| 2026-12-31 | **Linguagem núcleo: Go** | Reutiliza o ecossistema do rclone (backends prontos p/ ~70 provedores) e cgofuse para WinFsp/FUSE/macFUSE. |
| 2026-12-31 | **Backends via rclone** | rclone (licença MIT) já implementa SMB, FTP, SFTP, OneDrive, Google Drive, Mega, SharePoint, S3, WebDAV etc. Não reinventar protocolo. |
| 2026-12-31 | **GUI: Wails** (webview nativo + Go) | Mantém monorepo em Go; UI moderna com frontend web. Alternativa futura: Tauri, se a UI exigir. |
| 2026-12-31 | **Licença: Open Source (GPLv3)** | Permite usar WinFsp (GPLv3) sem custo de licença comercial. Se mudar para closed-source, comprar licença WinFsp (~USD 490/dev/ano — confirmar valor atual). |
| 2026-12-31 | **MVP: Windows primeiro** | Maior mercado do nicho (público RaiDrive). Arquitetura cross-platform desde o início, mas Linux/macOS entram após validação. |
| 2026-12-31 | **Repo: github.com/Superard/anducore-rdd** | Público, branch `main`. `gh` autenticado como Superard, git ops via SSH. Identidade de commit local: `Andre Ricardo Duarte <support@anducore.com>`. |

## 2.1 Ambiente de desenvolvimento (máquina Windows de andre)

> ATENÇÃO: o repositório vive dentro do **OneDrive**
> (`C:\Users\andre\OneDrive\Clientes\Anducore\RDD`). Sync do OneDrive pode
> corromper/duplicar `.git` — considerar mover para fora do OneDrive ou
> excluir `.git` do sync.

| Ferramenta | Versão | Local / nota |
|---|---|---|
| Go | 1.27.5 windows/amd64 | no PATH |
| git | 2.56.1 | no PATH |
| gh CLI | 2.108.0 | `C:\Program Files\GitHub CLI\gh.exe` (fora do PATH do bash; autenticado como Superard via keyring) |
| gcc | MinGW-w64 UCRT 16.2.0 (WinLibs POSIX) | `C:\Users\andre\AppData\Local\Microsoft\WinGet\Packages\BrechtSanders.WinLibs.POSIX.UCRT_Microsoft.Winget.Source_8wekyb3d8bbwe\mingw64\bin` |
| WinFsp runtime | 2.2.26323 | instalado via winget (driver ativo, `C:\Program Files (x86)\WinFsp\bin`) |
| WinFsp dev files | 2.2 | `C:\Users\andre\opt\winfsp\inc` e `...\lib` — ver nota abaixo |
| Node | 26.15.1 | para frontend Wails depois |
| Wails CLI | — | instalar quando chegar na Fase da GUI: `go install github.com/wailsapp/wails/v2/cmd/wails@latest` |

**WinFsp dev files — descoberta importante:** o MSI do WinFsp instalado pelo
winget NÃO inclui headers/libs (só runtime). Extrair sem elevação com:
`msiexec /a winfsp.msi /qn TARGETDIR=<dir>` → copiar `DYNAMIC\inc` e
`DYNAMIC\lib`. (msiexec /i é bloqueado por política sem admin.)

**Build CGO no Windows — variáveis obrigatórias nesta máquina** (cgofuse
inclui `<fuse_common.h>`, portanto o -I aponta para `inc\fuse`, não `inc`):

```sh
export PATH="/c/Users/andre/AppData/Local/Microsoft/WinGet/Packages/BrechtSanders.WinLibs.POSIX.UCRT_Microsoft.Winget.Source_8wekyb3d8bbwe/mingw64/bin:$PATH"
export CGO_ENABLED=1
export CGO_CFLAGS="-IC:/Users/andre/opt/winfsp/inc/fuse"
export CGO_LDFLAGS="-LC:/Users/andre/opt/winfsp/lib -lwinfsp-x64"
```

Verificado 2026-12-31: `github.com/winfsp/cgofuse v1.6.0` compila e roda com
essa config. |

## 3. Arquitetura

```
┌─────────────────┐  ┌─────────────────┐
│   GUI (Wails)   │  │   CLI (rdd)     │        ← por usuário
└────────┬────────┘  └────────┬────────┘
         │   IPC local (gRPC/HTTP em loopback   │
         │   ou named pipe/socket, c/ token)   │
┌────────▼────────────────────────────────────┐
│            rdd-daemon (serviço)             │
│  • gerenciador de conexões/montagens        │
│  • cofre de credenciais (keyring nativo)    │
│  • rclone embutido como biblioteca          │
│  • cache, throttle, retry, watcher          │
└────────┬────────────────────────────────────┘
         │ cgofuse
┌────────▼────────┐  ┌───────────┐  ┌───────────┐
│ WinFsp (Win)    │  │ libfuse3  │  │ macFUSE / │
│                 │  │ (Linux)   │  │ FUSE-T    │
│                 │  │           │  │ (macOS)   │
└─────────────────┘  └───────────┘  └───────────┘
```

**Componentes:**

1. **rdd-daemon** — serviço de sistema (Windows Service / systemd / launchd).
   - Em modo *disco local*, roda como SYSTEM/root → montagem visível a todos.
   - Em modo *unidade compartilhada*, pode rodar por sessão ou delegar ao
     serviço com `allow_other`.
   - Autenticação IPC por token aleatório gerado na instalação (evitar que
     qualquer processo local monte/leia unidades alheias).
2. **GUI** — Wails: gerenciar contas (OAuth), criar/configurar montagens,
   status, logs, preferências.
3. **CLI `rdd`** — mesmo IPC do daemon; útil p/ scripts, headless e CI.
4. **Integração rclone** — avaliar duas abordagens (decidir na Fase 0):
   - **A:** importar `github.com/rclone/rclone/...` como biblioteca e usar
     `github.com/winfsp/cgofuse` diretamente → controle fino, maior acoplamento
     às APIs internas do rclone.
   - **B:** embutir/acompanhar binário rclone e controlar via `rclone rc`
     (HTTP API) → isolamento, upgrade fácil, menos controle. *(Verificar
     `rclone/librclone`, que expõe interface de biblioteca oficial.)*

### Notas de montagem por plataforma (para não redescobrir)

- **Windows:** WinFsp via cgofuse. WinFsp suporta dois "sabores" de volume:
  - *Network drive* (como RaiDrive, via Network Provider) — letra por sessão;
  - *Local disk* — volume no namespace global, visível a todos os usuários
    quando montado por serviço. É o que implementa o modo "disco local".
  - Montar como serviço: `golang.org/x/sys/windows/svc` ou WinFsp.Launcher.
  - Letra de unidade mapeada numa sessão NÃO é visível em outras — para o modo
    disco usar mountpoint global (`\\.\rdd` / pasta ou letra via Launcher).
- **Linux:** libfuse3 + `fusermount3`; sistema-wide via `user_allow_other` em
  `/etc/fuse.conf` + mount systemd unit ou fstab `_netdev`.
- **macOS:** macFUSE exige kext/approval do usuário (ruim em Apple Silicon).
  Avaliar **FUSE-T** (NFSv4 loopback, sem kext, instalação mais suave) como
  alternativa. Pontos de mount em `/Volumes/<nome>`.

## 4. Segurança e credenciais

- Cofre: `github.com/zalando/go-keyring` → Windows Credential Manager,
  macOS Keychain, Linux Secret Service (libsecret). Fallback: arquivo
  criptografado com chave derivada por DPAPI/Keychain.
- **OAuth:** registrar apps próprios da Anducore — NÃO usar client_id do
  rclone (compartilhado, com rate limit e marca do rclone no consent screen).
  - Google Drive: Google Cloud Console (OAuth client, escopo `drive` ou
    `drive.readonly` configurável).
  - OneDrive/SharePoint: Microsoft Entra ID (Azure portal), escopos Files.
  - Mega e outros: login/senha ou token conforme backend.
- Fluxo OAuth em desktop: loopback redirect (`http://127.0.0.1:PORT/callback`)
  conforme RFC 8252. PKCE obrigatório.
- Nunca logar tokens/senhas. Redigir em logs.
- Comunicação IPC do daemon: bind em 127.0.0.1 + token; named pipe com ACL.

## 5. Distribuição

- **Windows:** instalador Inno Setup/WiX + bundle WinFsp (permitido sob GPLv3
  p/ OSS; confirmar termos atuais). Assinatura Authenticode (cert OV; EV ideal
  para evitar SmartScreen no início).
- **Linux:** pacotes `.deb`/`.rpm` + AppImage; FUSE3 como dependência.
- **macOS:** `.app` universal (arm64+x86_64), notarização Apple; macFUSE ou
  FUSE-T como pré-requisito/instalador.
- Instalador registra serviço, CLI no PATH e GUI no menu iniciar/dock.

## 6. Diferenciais propostos vs RaiDrive (sugestões)

1. **Criptografia client-side** (estilo rclone `crypt`): pasta criptografada
   transparente dentro de qualquer provedor — nuvens veem só ciphertext.
2. **Cache offline inteligente:** arquivos marcados ficam disponíveis offline;
   sync de volta ao reconectar (modo "sempre disponível" do OneDrive, p/ tudo).
3. **Sync/backup bidirecional agendado** além do mount (rclone sync embutido).
4. **Perfis portáteis:** exportar/importar configurações criptografadas entre
   máquinas; modo portable (rodar de pendrive).
5. **Multi-usuário real:** modo disco local por serviço com credenciais por
   montagem (não por sessão) — cenário servidor/estação compartilhada.
6. **Compressão/dedup** opcional por montagem (backends `chunker`/`compress`).
7. **Limite de banda e agendamento** (horário de backup, throttle diurno).
8. **Overlay no Explorer/Finder:** ícones de status (sincronizado/pendente)
   — extension Windows Shell / Finder Sync.
9. **Saúde da montagem:** remount automático em mudança de rede/wake, fila de
   retry, métricas e log unificado.

## 7. Roadmap

- **Fase 0 — Fundação:** repo git, monorepo Go, decisão A/B de integração
  rclone (§3), spike: montar 1 pasta local via cgofuse no Windows.
- **Fase 1 — MVP Windows:** daemon + mount SMB/SFTP/FTP + letra de unidade
  por usuário; CLI mínimo; GUI de conexões; cofre de credenciais.
- **Fase 2 — Nuvem + modo disco:** OAuth (OneDrive, GDrive, Mega, SharePoint);
  serviço SYSTEM + montagem "disco local" para todos os usuários.
- **Fase 3 — Linux:** port daemon (systemd, FUSE3, Secret Service), pacotes.
- **Fase 4 — macOS:** port daemon (launchd, macFUSE/FUSE-T, Keychain),
  notarização.
- **Fase 5 — Diferenciais:** crypt, cache offline, sync agendado, overlays.
- **Fase 6 — Polimento:** instaladores, auto-update, telemetria opt-in,
  docs, site.

## 8. Estrutura de repositório (proposta)

```
RDD/
├── AGENTS.md            ← este arquivo
├── cmd/
│   ├── rdd/             ← CLI
│   ├── rdd-daemon/      ← serviço
│   └── rdd-gui/         ← Wails app
├── internal/
│   ├── mount/           ← abstração cgofuse por OS
│   ├── providers/       ← config de backends rclone
│   ├── vault/           ← credenciais (keyring)
│   ├── ipc/             ← API daemon <-> clientes
│   └── service/         ← windows svc / systemd / launchd
├── packaging/           ← Inno/WiX, deb, rpm, pkg, notarize scripts
├── docs/
├── go.mod
└── Makefile             ← alvos: build, test, package-win, ...
```

## 9. Comandos

```sh
go build ./...        # compila tudo (sem CGO até o mount engine chegar)
go vet ./...          # lint básico
gofmt -l .            # deve imprimir nada
go test ./...         # testes
make build            # binários em bin/
```

Com CGO/WinFsp (mount engine no Windows): exportar antes as variáveis da
§2.1.

## 10. Riscos e pontos abertos

- [x] Licença WinFsp GPLv3 p/ redistribuição do driver no instalador OSS —
      resolvido pela escolha GPLv3 do projeto (revisitar se mudar p/ comercial).
- [ ] macFUSE: licença restringe redistribuição comercial; OSS ok? Avaliar
      FUSE-T como caminho principal no macOS.
- [ ] rclone embutido como lib (A) vs `rclone rc` subprocesso (B) — spike Fase 0.
- [ ] OAuth: criar e aprovar apps Anducore no Google Cloud e Entra ID
      (verificação de app Google pode levar semanas — iniciar cedo).
- [ ] Assinatura de código: custos de certificado Authenticode + Apple
      Developer Program (~USD 99/ano).
- [ ] Performance: WinFsp+rclone tem overhead; benchmark vs RaiDrive;
      tunar `vfs-cache-mode`.
- [ ] Antivírus/EDR podem flagar drivers FUSE — testar cedo no Defender.

## 11. Convenções do projeto

- Idioma de código e comentários: **inglês**; docs voltadas ao usuário: PT-BR/EN.
- Commits: Conventional Commits. Branches: `main` + feature branches.
- CI (a configurar): GitHub Actions — build/test nas 3 plataformas.
- Dependências novas: preferir versões com >7 dias de publicação.
