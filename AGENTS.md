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
| 2026-12-31 | **Repo: github.com/anducore/anducore-rdd** | Público, branch `main`. `gh` autenticado como Anducore, git ops via SSH. Identidade de commit local: `Andre Ricardo Duarte <support@anducore.com>`. |
| 2026-12-31 | **Integração rclone: biblioteca embutida (opção A)** — CONFIRMADA | Spike validou mount local e remoto (SFTP) end-to-end. Ver §3.1. |

## 2.1 Ambiente de desenvolvimento

**Multi-máquina (decisão 2026-12-31):** um clone por computador,
sincronizado via GitHub (push/pull) — NÃO trabalhar o repo dentro de
pasta sincronizada (OneDrive) nem em share SMB (git+SMB = locking frágil,
lento, falha offline). Máquina nova: `scripts/bootstrap-windows.sh` +
`source scripts/dev-env.sh` (paths autodetectados).

> Repo na máquina de andre: `C:\dev\anducore\RDD` (fora do OneDrive desde
> 2026-12-31). Perfil GitHub renomeado de `Superard` para `Anducore`.

| Ferramenta | Versão | Local / nota |
|---|---|---|
| Go | 1.27.5 windows/amd64 | no PATH |
| git | 2.56.1 | no PATH |
| gh CLI | 2.108.0 | `C:\Program Files\GitHub CLI\gh.exe` (fora do PATH do bash; autenticado como Anducore via keyring) |
| gcc | MinGW-w64 UCRT 16.2.0 (WinLibs POSIX) | `C:\Users\andre\AppData\Local\Microsoft\WinGet\Packages\BrechtSanders.WinLibs.POSIX.UCRT_Microsoft.Winget.Source_8wekyb3d8bbwe\mingw64\bin` |
| WinFsp runtime | 2.2.26323 | instalado via winget (driver ativo, `C:\Program Files (x86)\WinFsp\bin`) |
| WinFsp dev files | 2.2 | `C:\Users\andre\opt\winfsp\inc` e `...\lib` — ver nota abaixo |
| Node | 26.15.1 | para frontend Wails depois |
| Wails CLI | — | instalar quando chegar na Fase da GUI: `go install github.com/wailsapp/wails/v2/cmd/wails@latest` |

**WinFsp dev files — descobertas importantes:**

- O MSI do WinFsp instalado pelo winget NÃO inclui headers (só runtime).
  Extrair sem elevação: `msiexec /a winfsp.msi /qn TARGETDIR=<dir>` →
  `DYNAMIC\inc`. (`msiexec /i` é bloqueado por política sem admin.)
- **cgofuse não linka contra winfsp-x64.lib** — carrega a DLL em runtime.
  Apenas os *headers* são necessários para compilar.
- Headers vendored em `third_party/winfsp/inc/` (mesma licença GPLv3) →
  qualquer clone compila sem instalar o SDK; runtime ainda exige WinFsp
  instalado (instalador do app deve bundlá-lo).
- `-I` para MinGW gcc deve ser path Windows (`C:/...`), não MSYS (`/c/...`).
  `scripts/dev-env.sh` resolve via `cygpath -m`.

**Build CGO no Windows nesta máquina:**

```sh
source scripts/dev-env.sh   # gcc + WinFsp bin + CGO_CFLAGS (third_party)
go build -tags cmount -o bin/rdd-daemon.exe ./cmd/rdd-daemon
```

O build tag `cmount` é OBRIGATÓRIO (o pacote `cmd/cmount` do rclone só
compila com ele). Sem o tag, `internal/mount` usa stub → mounts falham com
`ErrNoMountSupport`. |

## 3. Arquitetura

```
┌─────────────────┐  ┌─────────────────┐
│   GUI (Wails)   │  │   CLI (rdd)     │        ← por usuário
└────────┬────────┘  └────────┬────────┘
         │   IPC local: HTTP 127.0.0.1:PORTA-   │
         │   ALEATÓRIA + Bearer token           │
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
4. **Integração rclone — DECIDIDO: biblioteca embutida (opção A).**
   Verificado por spike em 2026-12-31 (mount local + SFTP real funcionando).
   Reutiliza `vfs` + `mountlib` do rclone: todo o motor de VFS, cache e os
   ~70 backends vêm de graça.

### 3.1 Spike — como montar com rclone como lib (receita validada)

```go
import (
    _ "github.com/rclone/rclone/cmd/cmount"   // registra MountFn (precisa -tags cmount)
    "github.com/rclone/rclone/cmd/mountlib"
    "github.com/rclone/rclone/fs"
    "github.com/rclone/rclone/vfs/vfscommon"
)

f, _ := fs.NewFs(ctx, remote)               // remote: path | "name:path" | ":sftp,...:/"
mountOpt := mountlib.Opt                    // defaults carregados no init()
mountOpt.VolumeName = "..."
vfsOpt := vfscommon.Opt                     // idem (RegisterGlobalOptions aplica defaults)
_, mountFn := mountlib.ResolveMountMethod("cmount")
mnt := mountlib.NewMountPoint(mountFn, "T:", f, &mountOpt, &vfsOpt)
mnt.Ctx = ctx
mnt.Mount()      // retorna quando o mountpoint está ativo
mnt.Unmount()    // desmonta
```

- Remotes ad-hoc via **connection string**: `:sftp,host=H,port=22,user=U,pass=OBSC:/path`
  — senha precisa estar "obscured" (`rdd-daemon obscure <senha>` gera).
- `"*"` como mountpoint → WinFsp auto-atribui letra livre.
- `mountOpt.NetworkMode=true` → aparece como unidade de rede; `false` → disco.
- Kill no processo desmonta limpo (WinFsp destaca o volume).
- Binário daemon ≈ **79 MB** com 10 backends importados (rclone é grande;
  avaliar `--ldflags -s -w`, já aplicado; ou reduzir lista de backends).
- Testado: `test.rebex.net` (SFTP público, demo/password) montou e leu
  `readme.txt` pelo drive `U:`.
- ✅ SFTP host key resolvido: `providers.NormalizeRemote` injeta
  `pin_host_key=true` (TOFU do rclone 1.76) quando o remote não traz
  `known_hosts_file`/`host_keys`/`pin_host_key`. Usuário pode desligar com
  `pin_host_key=false` ou usar `known_hosts_file` para validação estrita.
- ⚠️ cgofuse inicia um "service" WinFsp interno por mount — o nome do serviço
  deriva do nome do binário (apareceu "The service rdd-daemon has been started").

### 3.2 IPC implementado (Fase 1)

- Daemon: `rdd-daemon serve` → HTTP em `127.0.0.1:0` (porta aleatória),
  token Bearer aleatório de 24 bytes. Endereço+token persistidos em
  `daemon.json` (0600) no dir de dados por usuário.
- Dir de dados: `internal/config` → `%LOCALAPPDATA%\Anducore\RDD`
  (UserCacheDir). Arquivos: `daemon.json`, `connections.json`.
- Endpoints: `GET /v1/status` · `GET /v1/mounts` · `POST /v1/mounts` ·
  `DELETE /v1/mounts/{id}` · `GET /v1/connections` ·
  `PUT /v1/connections/{name}` · `DELETE /v1/connections/{name}`.
- Perfis (`providers.Profile`): JSON com type rclone + options; segredos
  NUNCA no arquivo — só nomes de campos (`secrets: {pass: true}`); valores
  no vault (`conn.<nome>.<campo>`).
- `Profile.Remote(secrets)` monta a connection string `:type,k=v,...:root`;
  campos `IsPassword` do backend são obscure() automaticamente.
- `providers.NormalizeRemote(remote)` — funil de TODOS os remotes antes de
  `fs.NewFs` (chamado em `mount.Manager.Mount`): obscure plaintext em campos
  `IsPassword` (aceita `pass=senha` direto), injeta `pin_host_key` p/ SFTP,
  re-escapa valores (url com `:` precisa aspas na entrada do usuário!).
- `providers.SealRemote/UnsealRemote` — campos "credential-like"
  (IsPassword ou Sensitive com nome `pass|secret|key|token|credential|private`)
  são obscure()'d para repouso (mounts.json); Unseal restaura os Sensitivos
  não-password antes de `fs.NewFs`. Mesmo modelo de segurança do rclone.conf.
- `providers.RedactRemote` — mascara credenciais como `***` p/ logs/UI;
  usado em `mount.Info.Remote` (host/user continuam visíveis).
- ⚠️ rclone marca `IsPassword` ≠ `Sensitive`: `s3.secret_access_key` é só
  Sensitive (vai plaintext na connstring) — por isso seal + redact existem.
- Persistência: `rdd mount --save` → `mounts.json` (remotes selados;
  mounts `--conn` guardam só o nome da conexão, segredos ficam no vault).
  `serve` remonta automaticamente ao iniciar (`remountSaved`).
- **Auto-update (2027-01-02):** `internal/updater` + `internal/version`
  (versão injetada por `-ldflags -X` nos builds de release).
  - Check: GET api.github.com/repos/Anducore/anducore-rdd/releases/latest
    a cada 24h + na subida do daemon; cache em `update.json`.
  - Indicador: `update` em `/v1/status` + `rdd status` + item de menu no
    `rdd-tray` ("Update available: vX" aparece quando `update.available`).
  - Apply: `rdd update` / `POST /v1/update` → baixa asset
    `rdd_<goos>_<goarch>.zip|tar.gz` da release, verifica sha256 contra
    `checksums.txt` da release, extrai em `<datadir>/update-staging` e
    lança o NOVO `rdd-daemon apply-update --target <instdir> --pid <pid>
    --staging <dir> -- serve [...]`. O helper espera o daemon sair
    (waitExit), move binários com backup `.old` e roda `serve` de novo.
    Staging é limpo no próximo boot (helper não apaga o próprio exe).
  - Assets publicados pelo workflow `.github/workflows/release.yml`
    em tags `v*`: windows/amd64+linux/amd64+darwin/arm64 + checksums.txt.
- **Tray (`cmd/rdd-tray`, Windows):** getlantern/systray — status do
  daemon, lista de mounts (clique desmonta), indicador de update,
  abrir pasta de dados, parar daemon, sair. Ícone `cmd/rdd-tray/icon.ico`
  (PNG-in-ICO gerado). Stub `main_other.go` p/ build passar nas 3 plataformas.
- **Instalador:** `installer/rdd.iss` (Inno Setup 6, `PrivilegesRequired=lowest`)
  instala em `%LOCALAPPDATA%\Programs\Anducore\RDD`, PATH do usuário, autostart
  do tray no logon, alerta se WinFsp ausente. Build: `ISCC.exe installer/rdd.iss`
  → `dist/rdd-setup-<ver>.exe`.
- Shutdown do daemon: remove daemon.json + desmonta tudo.
- TODO segurança IPC: hoje qualquer processo do mesmo usuário pode ler
  daemon.json e usar a API (0600 ajuda vs outros usuários). Para o modo
  "disco local" (daemon como SYSTEM), endurecer: named pipe com ACL /
  verificar PID+token assinado.

### 3.3 Modo sistema ("disco local") — implementado (esqueleto)

- `internal/config`: `SystemDir()` → `%ProgramData%\Anducore\RDD` (Win),
  `/var/lib` (Linux), `/Library/Application Support` (macOS).
- `rdd-daemon serve --system` → daemon.json + connections.json no
  SystemDir (visível a todos os usuários).
- `internal/service` (Windows): `service install` registra serviço
  `AnducoreRDD` (auto-start, SCM roda `service run`); `service run` usa
  `svc.IsWindowsService` + `svc.Run` sobre `serveAll(ctx, system=true)`.
  Requer admin para install/remove.
- Auto-spawn por usuário: `rdd` CLI chama `ipc.DialOrSpawn()` — sobe
  `rdd-daemon serve` detached (modo por-usuário) quando não há daemon.
  Stale daemon.json é detectado via probe e substituído.
- ⚠️ Pendente modo sistema: segredos no vault ficam por-conta — serviço
  SYSTEM tem Credential Manager próprio; perfis/segredos devem ser
  criados via API do daemon SYSTEM (GUI fará isso) — documentar para
  usuários não editarem connections.json manualmente.
- ⚠️ Mount como SYSTEM: WinFsp deve apresentar o volume no namespace
  global para "Local Disk" de verdade — `mountOpt` extra pode ser
  necessário (avaliar `-o VolumePrefix=` / WinFsp Launcher).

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

- **Fase 0 — Fundação ✅ (2026-12-31):** repo git, monorepo Go, decisão A
  (rclone embutido), spike validado: mount local `T:` e SFTP remoto `U:`
  com leitura/escrita. `internal/mount` (Manager) funcional.
- **Fase 1 — MVP Windows (parcial ✅ 2026-12-31):** daemon `serve` + IPC
  API + CLI (`status/mounts/mount/unmount/conn/backends`), mount de
  conexões salvas com segredos no vault, auto-spawn do daemon, serviço
  Windows (esqueleto), CI verde nas 3 plataformas.
- **Fase 1b — Provedores sem-OAuth ✅ (2026-12-31):** smoke test completo
  com servidores de teste locais — ver §3.4. Persistência de mounts
  (`--save` → mounts.json selado + auto-remount), obscure automático de
  senhas em qualquer remote, SFTP TOFU (pin_host_key). Falta: GUI, OAuth,
  `service install` real (precisa admin/UAC).

### 3.4 Smoke test de provedores (validado em 2026-12-31)

| Provedor | Servidor de teste | Resultado |
|---|---|---|
| local | pasta `T:` | ✅ leitura+escrita |
| SFTP | `test.rebex.net` demo/password → `U:` | ✅ leitura (srv read-only) |
| FTP | `test.rebex.net` demo/password → `F:` | ✅ leitura (srv read-only) |
| WebDAV | wsgidav 4.4.1 local :8080 (basic auth) → `W:` | ✅ leitura+escrita |
| SMB | Samba 4.23 no WSL :4445 → `S:`/`Y:` | ✅ leitura+escrita+persist |
| S3 | `rclone serve s3` local :9000 → `X:` | ✅ leitura |

**Servidores de teste (receita p/ repetir em qualquer máquina):**

- **WebDAV:** `pip install wsgidav cheroot`; config com
  `domain_controller: wsgidav.dc.simple_dc.SimpleDomainController` +
  `simple_dc.user_mapping."*".<user>.password` (config em
  `C:\dev\anducore\test-shares\wsgidav.yaml`); `wsgidav -c wsgidav.yaml`.
- **SMB:** `wsl -u root apt-get install samba`; `smb ports = 4445` no
  smb.conf (445 já é do Windows; WSL2 encaminha localhost→WSL); criar
  usuário + `smbpasswd -a`; `smbd -D`; share precisa de chown p/ o user
  (senão escrita falha silenciosamente no VFS). Outbound 445 é bloqueado
  por muitos ISPs → internet SMB falha, usar local.
- **S3:** MinIO OSS foi ARQUIVADO (dl.min.io devolve 410) — usar
  `rclone serve s3 <dir> --addr 127.0.0.1:9000 --auth-key KEY,SECRET`
  (binário standalone rclone.exe) ou SeaweedFS.
- **impacket smbserver.py:** instalável mas Defender/AV provavelmente
  flaga como hacktool — prefira Samba no WSL.
- ⚠️ Connstring: valores com `:` ou `/` PRECISAM de aspas
  (`url='http://host:8080'`); escapeValue do profile cuida disso nas
  conexões salvas, mas `rdd mount` raw depende do usuário.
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
source scripts/dev-env.sh   # Windows/git-bash: gcc, WinFsp bin, CGO flags

go build ./...                                          # compila tudo (stub mount)
go build -tags cmount -o bin/rdd-daemon ./cmd/rdd-daemon # daemon c/ mount real
go build -o bin/rdd ./cmd/rdd                            # CLI
go vet ./... && gofmt -l . && go test ./...              # checks
make build                                              # idem (unix)

# teste manual de mount (WinFsp instalado):
bin/rdd-daemon mount C:\alguma\pasta T: -volname Teste
bin/rdd-daemon mount ":sftp,host=test.rebex.net,user=demo,pass=$(bin/rdd-daemon obscure password):/" U: -net
```

CI: `.github/workflows/ci.yml` — windows+ubuntu com `cmount`, macOS stub.

## 10. Riscos e pontos abertos

- [x] Licença WinFsp GPLv3 p/ redistribuição do driver no instalador OSS —
      resolvido pela escolha GPLv3 do projeto (revisitar se mudar p/ comercial).
- [ ] macFUSE: licença restringe redistribuição comercial; OSS ok? Avaliar
      FUSE-T como caminho principal no macOS.
- [x] rclone embutido como lib (A) vs `rclone rc` subprocesso (B) —
      **decidido: A**, validado por spike (§3.1).
- [ ] OAuth: criar e aprovar apps Anducore no Google Cloud e Entra ID
      (verificação de app Google pode levar semanas — iniciar cedo).
      **Bloqueado no usuário** — requer contas/consoles pessoais.
- [ ] Testar `rdd-daemon service install` como admin (UAC) e validar
      mount "disco local" como SYSTEM. **Bloqueado no usuário.**
- [x] Multi-máquina: resolvido via clone por máquina + GitHub
      (§2.1). Pasta sincronizada/SMB descartados. Falta só migrar o
      clone atual desta máquina para fora do OneDrive quando o usuário
      quiser.
- [ ] Assinatura de código: custos de certificado Authenticode + Apple
      Developer Program (~USD 99/ano).
- [ ] Performance: WinFsp+rclone tem overhead; benchmark vs RaiDrive;
      tunar `vfs-cache-mode`.
- [ ] Antivírus/EDR podem flagar drivers FUSE — testar cedo no Defender.

## 11. Convenções do projeto

- Idioma de código e comentários: **inglês**; docs voltadas ao usuário: PT-BR/EN.
- Commits: Conventional Commits. Branches: `main` + feature branches.
- CI: GitHub Actions `.github/workflows/ci.yml` — build/test nas 3
  plataformas (win+linux com `cmount`, macOS stub). VERDE em 2026-12-31.
  Armadilha resolvida: no git-bash do runner, `$PWD` é MSYS-style —
  usar `pwd -W` para paths que o gcc MinGW recebe.
- Dependências novas: preferir versões com >7 dias de publicação.
