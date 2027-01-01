<p align="center">
  <a href="README.md">English</a> | <b>Português</b>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.png">
    <img src="docs/assets/logo-light.png" alt="Logo do GoAnime" width="160">
  </picture>
</p>

<h1 align="center">GoAnime</h1>

<p align="center">
  <a href="https://github.com/alvarorichard/GoAnime/actions/workflows/ci.yml"><img src="https://github.com/alvarorichard/GoAnime/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/alvarorichard/GoAnime/releases/latest"><img src="https://img.shields.io/github/v/release/alvarorichard/GoAnime" alt="Última versão"></a>
  <a href="https://pkg.go.dev/github.com/alvarorichard/Goanime/v2/pkg/goanime"><img src="https://pkg.go.dev/badge/github.com/alvarorichard/Goanime/v2/pkg/goanime.svg" alt="Go Reference"></a>
  <a href="https://aur.archlinux.org/packages/goanime"><img src="https://img.shields.io/aur/version/goanime" alt="AUR"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/alvarorichard/GoAnime" alt="Licença"></a>
</p>

O GoAnime é um aplicativo de terminal para buscar, assistir e baixar animes,
filmes e séries em português e inglês. Ele pesquisa em várias fontes ao mesmo
tempo, reproduz o episódio escolhido no [mpv](https://mpv.io/) e guarda o
ponto em que você parou.

<p align="center">
  <img src="docs/demo/demo.gif" alt="Buscando um título no GoAnime, escolhendo nos resultados e assistindo" width="800">
</p>

É um único binário para Linux, macOS e Windows, e só precisa do mpv para
assistir. O [FFmpeg](https://ffmpeg.org/) é opcional: os downloads o usam para
embutir legendas, e o upscaling de vídeos depende dele.

## Conteúdo

- [Recursos](#recursos)
- [Instalação](#instalação)
- [Uso](#uso)
- [Fontes](#fontes)
- [Configuração](#configuração)
- [Arquivos](#arquivos)
- [Solução de problemas](#solução-de-problemas)
- [Usando o GoAnime como biblioteca](#usando-o-goanime-como-biblioteca)
- [Contribuindo](#contribuindo)
- [Comunidade](#comunidade)
- [Agradecimentos](#agradecimentos)
- [Aviso legal](#aviso-legal)
- [Licença](#licença)

## Recursos

- Pesquisa em todas as fontes ativas em paralelo e passa para outra fonte
  quando uma falha.
- Animes legendados e dublados em português e inglês, além de filmes e séries
  em português.
- Reprodução com escolha de qualidade, ou download de um episódio, de um
  intervalo ou da série inteira.
- Downloads salvos com nomes compatíveis com o Plex (`Anime - S01E01.mp4`).
- Retoma a reprodução e lembra os episódios assistidos.
- Pula a abertura pelo menu do player, usando os tempos do AniSkip.
- Discord Rich Presence.
- Upscaling com Anime4K em tempo real enquanto você assiste, ou de arquivos de
  vídeo e imagem.
- Atualiza a si mesmo com `goanime --update` e pode restaurar o binário anterior com `goanime --rollback`.

## Instalação

O GoAnime usa o [mpv](https://mpv.io/) para reproduzir vídeos. Instale o mpv
antes, a menos que use o instalador do Windows, que já o inclui.

Há binários prontos para todas as plataformas na
[página de releases](https://github.com/alvarorichard/GoAnime/releases/latest).

Os binários das releases têm estes requisitos mínimos:

| Plataforma | Mínimo | Arquiteturas |
| ---------- | ------ | ------------ |
| Linux      | glibc 2.34 (compilado no AlmaLinux 9) | x86_64, ARM64 |
| macOS      | 13.0   | Universal: Intel x86_64 + Apple Silicon ARM64 |
| Windows    | 10     | x86_64 |

### Windows

O GoAnime é distribuído como instalador per-user e como ZIP portátil. Nenhum
dos dois precisa de administrador.

Baixe e execute o `GoAnime-Installer-<versão>.exe` da
[última release](https://github.com/alvarorichard/GoAnime/releases/latest).
Ele instala o GoAnime e o mpv em `%LOCALAPPDATA%\Programs\GoAnime` e adiciona
essa pasta e a subpasta `bin` ao seu `PATH` **de usuário**. Não pede UAC. Se
encontrar uma instalação 1.x para todos os usuários, o instalador pede que você
a desinstale antes, para que duas cópias não disputem o `PATH`.

Se preferir não usar o instalador, baixe o `goanime-windows-amd64.zip`,
extraia o `goanime-windows-amd64.exe`, renomeie para `goanime.exe` e coloque em
uma pasta do seu `PATH`. O arquivo não inclui o mpv:
[instale-o](https://mpv.io/installation/) separadamente. O GoAnime encontra o
`mpv.exe` no `PATH` ou na mesma pasta do `goanime.exe`.

**Binários sem assinatura e SmartScreen.** As releases do GoAnime não são
assinadas com um certificado Authenticode pago, então o SmartScreen pode
mostrar "O Windows protegeu o seu PC" na primeira execução do instalador ou do
`goanime.exe`. Esse aviso é esperado em um projeto sem assinatura; ele não
significa que o arquivo seja malicioso nem que seja seguro. Confira o SHA-256
com o `checksums-sha256.txt` (veja
[Verificando o download](#verificando-o-download)). Só se o hash bater,
escolha **Mais informações** → **Executar assim mesmo**. Nunca desative o
SmartScreen globalmente e nunca execute um arquivo cujo hash você não conferiu.

Quando você inicia o GoAnime sozinho (duplo clique, menu Iniciar ou atalho da
área de trabalho), ele roda no [Windows Terminal](https://aka.ms/terminal)
para a interface ter cor, UTF-8 e fallback de fontes. Se ele tiver aberto no
console clássico e o Windows Terminal não estiver instalado, o GoAnime tenta o
`winget` uma vez; quando o `winget` não existe, como no Windows Sandbox, ele
extrai a versão oficial x64 do Windows Terminal embutida no executável para
`%LOCALAPPDATA%\GoAnime\WindowsTerminal` e reabre por ela. Esse caminho não
precisa de rede nem de administrador; builds de outras arquiteturas baixam o
arquivo oficial. Sem uma cópia utilizável, o GoAnime continua no console
clássico. Defina `GOANIME_TERMINAL=conhost` para ficar no console clássico.

### macOS

```bash
brew install mpv
curl -Lo goanime https://github.com/alvarorichard/GoAnime/releases/latest/download/goanime-darwin-universal
chmod +x goanime
sudo mv goanime /usr/local/bin/
```

O binário é universal e roda tanto em Macs com Apple Silicon quanto com Intel.
Se você baixar pelo navegador em vez do `curl`, o macOS coloca o arquivo em
quarentena e se recusa a executá-lo; para liberar, rode
`xattr -d com.apple.quarantine /usr/local/bin/goanime`.

### Arch Linux

O GoAnime está disponível no [AUR](https://aur.archlinux.org/packages/goanime):

```bash
yay -S goanime
```

### Debian, Ubuntu, Fedora e outras distribuições

Instale o mpv pelo gerenciador de pacotes (`sudo apt install mpv` ou
`sudo dnf install mpv`) e depois:

```bash
curl -LO https://github.com/alvarorichard/GoAnime/releases/latest/download/goanime-linux-amd64.tar.gz
tar -xzf goanime-linux-amd64.tar.gz
sudo install goanime-linux-amd64 /usr/local/bin/goanime
```

Em ARM64, troque `amd64` por `arm64`.

### A partir do código-fonte

Com Go 1.27.5 ou mais recente:

```bash
go install github.com/alvarorichard/Goanime/v2/cmd/goanime@latest
```

O caminho do módulo v2 é `github.com/alvarorichard/Goanime/v2`; imports da
biblioteca precisam usar esse prefixo. O módulo v1 continua disponível no
caminho antigo.

O histórico de progresso usa SQLite e depende de CGO, então é preciso ter um
compilador C disponível na hora do build. Sem ele, o GoAnime compila e
funciona normalmente, mas não registra o progresso. Os binários das releases
já vêm com SQLite. Mais detalhes em
[docs/BUILD_OPTIONS.md](docs/BUILD_OPTIONS.md).

### Verificando o download

Toda release inclui o `checksums-sha256.txt` e sua assinatura minisign
`checksums-sha256.txt.minisig`, um SBOM SPDX (`goanime-<versão>.spdx.json`) e
atestados de artefato do GitHub (proveniência SLSA e atestado de SBOM).
Confira o que baixou:

```bash
sha256sum -c --ignore-missing checksums-sha256.txt   # Linux, após baixar o arquivo e os checksums
shasum -a 256 goanime                                 # macOS, a linha goanime-darwin-universal
Get-FileHash goanime-windows-amd64.zip                # Windows, no PowerShell
# Verifique o próprio manifesto de checksums (minisign):
minisign -V -P 'RWSy2CebiZzHgMdnf1JU4Ik3QlgVTQ+gpMKjbdE/dovVSgqaSM1N/5D0' -m checksums-sha256.txt
```

A mesma chave pública está embutida no updater. O `checksums-sha256.txt` é
publicado na mesma release dos binários, então o SHA-256 sozinho detecta um
download corrompido ou truncado, não uma release comprometida; a assinatura
minisign e os atestados da release cobrem isso:

```bash
gh attestation verify goanime-linux-amd64.tar.gz -R alvarorichard/GoAnime
gh attestation verify goanime-linux-amd64.tar.gz -R alvarorichard/GoAnime --predicate-type https://spdx.dev/Document/v2.3
```

Os binários de Windows e macOS não têm assinatura de código; o sistema
operacional pode avisar na primeira execução. As releases publicadas são
imutáveis, e [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES) lista as licenças dos
componentes incluídos e externos.

### Atualizando

| Instalado com                 | Atualize com                                                   |
| ----------------------------- | -------------------------------------------------------------- |
| Instalador do Windows (2.0.0+) | `goanime --update`, ou o instalador da nova versão             |
| Instalador do Windows (1.x)   | O instalador v2.0.0 uma vez; depois disso, `goanime --update`   |
| ZIP portátil do Windows       | `goanime --update`                                             |
| AUR                           | O seu AUR helper, por exemplo `yay -Syu`                       |
| Binário ou arquivo da release | `goanime --update`                                             |
| `go install`                  | O mesmo comando `go install`                                   |

O `goanime --update` verifica a assinatura minisign da release sobre o
`checksums-sha256.txt`, confere o SHA-256 do arquivo e executa o binário
baixado com `--version` antes de substituir qualquer coisa. Um lock exclusivo
impede que duas atualizações ou rollbacks rodem ao mesmo tempo. No Windows,
ele prepara o novo executável ao lado do que está em execução, deixa um helper
concluir a substituição depois que o GoAnime fecha e mantém o binário anterior
como `goanime.exe.backup` até a nova versão concluir uma sessão normal. Se a
nova versão não funcionar, `goanime --rollback` restaura o backup; veja
[docs/AUTO_UPDATE.md](docs/AUTO_UPDATE.md) para o fluxo completo.

O instalador per-user do Windows fica em uma pasta onde o usuário pode
escrever, então `goanime --update` não precisa de elevação. No Linux e no
macOS, se o executável estiver em uma pasta onde você não pode escrever, como
`/usr/local/bin`, rode `sudo goanime --update`.

## Uso

Rode `goanime` sem argumentos para abrir a tela inicial de busca. Digite um
nome e tecle enter, ou tecle `↓` para escolher nas listas abaixo: Continuar
reabre um episódio de onde você parou (`enter` retoma, `r` recomeça, `e` lista
os episódios, `x` remove) e Recentes repete uma busca passada com a contagem
de resultados. `tab` alterna o escopo entre ALL, PT-BR, ENGLISH e MOVIES/TV.
No resultado, escolha a versão com `←` `→` e, se for uma série, um episódio.
Pressione `F1` para ver os atalhos, inclusive enquanto digita uma busca ou filtra uma lista.
Use `Esc` ou `F1` para voltar ao mesmo campo.

Também dá para passar o nome direto:

```bash
goanime "one piece"
```

Use espaços no nome, não hífens.

### Biblioteca de downloads

Pressione **F4** ou **Ctrl+O** na busca ou na lista de episódios para abrir a
biblioteca. A seleção e o texto da busca ficam guardados enquanto você navega.

```bash
goanime --downloads                           # abrir a biblioteca
goanime --list-downloads                      # listar vídeos, datas, tamanhos e caminhos
goanime --set-download-dir "$HOME/Meus vídeos" # guardar uma pasta para os próximos downloads
goanime --reset-download-dir                  # restaurar as pastas padrão
```

`GOANIME_DOWNLOAD_DIR` define a pasta padrão de animes, filmes e séries, por
exemplo `export GOANIME_DOWNLOAD_DIR="$HOME/Videos/GoAnime"`. Ela precisa ficar
dentro da sua pasta pessoal e é criada se não existir. Tem prioridade sobre a
pasta salva, e o `-o` tem prioridade sobre ela.

| Tecla | Ação |
| --- | --- |
| ↑ ↓ ou j k | Percorrer a lista |
| Enter ou → | Abrir pasta ou assistir ao vídeo no mpv |
| ← ou Backspace | Subir uma pasta |
| Tab | Alternar entre todos os vídeos e as pastas da biblioteca |
| / | Buscar por título, temporada ou arquivo |
| o | Ordenar por data, nome ou tamanho |
| i / r | Ver detalhes / atualizar a lista |
| n | Criar uma pasta padrão ou colar um caminho |
| d | Explorar pastas e discos para escolher o destino |
| 0 | Restaurar as pastas originais |
| F1 / Esc | Ver atalhos / voltar um passo |

#### Escolher uma pasta pelo teclado

1. Pressione **d** na biblioteca. Se ela estiver vazia, **Enter** também abre o seletor.
2. Use **↑ ↓** e **Enter** para abrir uma pasta. **←** sobe um nível.
   Para ir direto a Downloads, à pasta padrão ou a um disco, abra **Locais e discos** com **Tab**.
3. Selecione **Usar esta pasta** ou **+ Criar pasta aqui**. Para criar, digite um
   nome como `Animes` e pressione **Enter**. Também é possível criar subpastas
   de uma vez, como `Animes/Temporada 1`.
4. Confira o caminho e pressione **Enter** para salvar como padrão. **Esc** volta
   sem salvar. O GoAnime só cria a pasta após a confirmação e verifica se pode
   gravar nela antes de guardar a preferência.

Use **/** para buscar na pasta aberta, **.** para mostrar pastas ocultas e **s**
para escolher a pasta destacada sem abri-la. **n** abre a criação de pasta
diretamente. Na biblioteca, **n** também aceita um caminho como `~/Vídeos/Animes`.

O destino vale para animes, filmes e séries. Os caminhos passados pela linha
de comando ficam dentro da pasta pessoal. Para salvar em outro disco, escolha
uma pasta pelo seletor. Se o disco estiver indisponível ao iniciar, o GoAnime
avisa e usa as pastas originais nessa execução. A opção `-o` ou `--download-dir`
tem prioridade durante uma execução.

A biblioteca lista os vídeos nas pastas padrão, na pasta salva e na pasta
de `-o` desta execução. Isso inclui outros vídeos que já estavam nessas pastas.
Mudar de destino não move nem exclui arquivos. Para consultar uma pasta antiga,
use `goanime --downloads -o ~/PastaAntiga`. Sem terminal interativo,
`--downloads` imprime a lista.

### Baixar por linha de comando

Por padrão, os animes vão para `~/.local/goanime/downloads/anime/`.

```bash
goanime -d "one piece" 1                  # episódio 1
goanime -d -r "naruto" 1-12               # episódios 1 a 12
goanime -d -a "one piece"                 # todos os episódios
goanime -d --quality 720p "frieren" 1     # uma qualidade específica
goanime -d -o ~/Anime "bleach" 10         # outra pasta
```

Escolha uma pasta dentro da sua pasta pessoal, sem links simbólicos no caminho.

Filmes e séries usam `-dm` e, por padrão, vão para `~/.local/goanime/downloads/movies/`:

```bash
goanime -dm "Interestelar"                # um filme
goanime -dm --type tv "Dark" 1 5          # temporada 1, episódio 5
goanime -dm -r "Dark" 1 1-5               # temporada 1, episódios 1 a 5
goanime -dm -a "Dark"                     # todas as temporadas
```

Alguns streams são baixados com o [yt-dlp](https://github.com/yt-dlp/yt-dlp),
que o GoAnime baixa sozinho na primeira vez que precisa dele.

Outras opções:

```bash
goanime --source animefire "jujutsu kaisen"   # buscar em uma única fonte
goanime --upscale --upscale-hq video.mp4      # upscale de um arquivo com Anime4K
goanime --update                              # atualizar para a última versão
goanime --rollback                            # restaurar o binário salvo pela última atualização
goanime --debug "naruto"                      # gerar um log de depuração
```

Rode `goanime -h` para ver todas as opções.

### Teclas

| Tecla                 | Ação                      |
| --------------------- | ------------------------- |
| `↑` `↓` ou `k` `j`    | Mover                     |
| Digitar, ou `/`       | Filtrar a lista           |
| `g` `G`               | Primeiro ou último item   |
| `Enter`               | Selecionar                |
| `Esc`                 | Voltar                    |
| `tab`                 | Trocar o escopo da busca (tela inicial) |
| `←` `→`               | Escolher uma versão (resultados) |
| `r` `e` `x`           | Do início, episódios, remover (lista Continuar) |
| `d` `D` `A` `m`       | Baixar um, intervalo, todos, opções (episódios) |

Num menu que mostra uma letra ao lado de cada opção, essa letra escolhe a
opção na hora; qualquer outra tecla continua filtrando.

A lista de episódios marca com ✓ os episódios que você terminou e com ◐ o que
você parou no meio, e abre onde você parou.

### Durante a reprodução

Enquanto o mpv reproduz, o terminal mostra o menu do player, com o quanto do
episódio já passou:

| Tecla | Opção                            | O que faz                                              |
| ----- | -------------------------------- | ------------------------------------------------------ |
| `n`   | Next episode                     | Reproduz o próximo episódio                            |
| `p`   | Previous episode                 | Reproduz o episódio anterior                           |
| `e`   | Select episode                   | Escolhe outro episódio da lista                        |
| `c`   | Change anime                     | Busca outro título                                     |
| `s`   | Skip intro                       | Pula a abertura, quando o AniSkip tem os tempos dela   |
| `a`   | Audio track                      | Troca a faixa de áudio, quando há mais de uma          |
| `t`   | Subtitles                        | Troca ou desliga as legendas, quando há alguma         |
| `Esc` | ← Back                           | Volta ao menu de download e reprodução                 |
| `q`   | Exit                             | Fecha o mpv e sai                                      |

Em filmes, o menu oferece Replay movie (`r`), Change movie (`c`), as opções de
faixa, ← Back e Exit. Quando um episódio ou filme tem progresso salvo, o
GoAnime pergunta se você quer continuar de onde parou.

### Upscaling em tempo real

A opção Real-time Upscale, no menu antes da reprodução, aplica os shaders do
[Anime4K](https://github.com/bloc97/Anime4K) no mpv. Na primeira vez, escolha
Setup shaders para baixá-los e depois escolha um modo. O nome de cada modo diz
para que ele serve, de Performance, para GPUs fracas, a Ultra, para fontes em
SD.

### Sua configuração do mpv

Quando o GoAnime encontra uma configuração sua, ele inicia o mpv com ela, então
`mpv.conf`, `input.conf`, scripts (uosc, thumbfast), script-opts e shaders em
`~/.config/mpv/` (`%APPDATA%\mpv` no Windows) valem como quando você roda o
mpv sozinho. O GoAnime procura em `$MPV_HOME`, `$XDG_CONFIG_HOME/mpv`,
`~/.config/mpv` e no antigo `~/.mpv`, e só conta uma pasta que tenha
`mpv.conf`, `input.conf`, `scripts`, `script-opts`, `script-modules`,
`shaders`, `fonts` ou `lua-settings`. Sem essa config, o GoAnime mantém o
início otimizado de antes (`--no-config`, `--profile=fast`), mais leve em
máquinas fracas.

Opções de linha de comando vencem o `mpv.conf`, então algumas que o GoAnime
precisa ficam fixas na reprodução dele: `keep-open`, `idle`, `loop-file` e
`loop-playlist` ficam desligados para o mpv fechar no fim do episódio, e
`resume-playback` fica desligado porque o GoAnime retoma da própria posição
salva. O GoAnime também define `hwdec=auto-safe` e a cadeia de fallback de
`vo`, para iniciar em máquinas onde a saída padrão do mpv falha; um `vo` ou
`hwdec` do seu `mpv.conf` é sobrescrito, então para usar o seu, abra o
arquivo direto no mpv. Ele não força `profile=fast` quando a sua config é carregada.

Para iniciar o mpv com `--no-config`, como nas versões anteriores, defina
`GOANIME_MPV_CONFIG=off` (também `0`, `false`, `no` ou `none`). Faça isso
primeiro quando a reprodução falhar e sua config for a suspeita.

## Fontes

O GoAnime busca em vários sites de anime e de filmes e séries ao mesmo tempo,
em inglês e português. São sites de terceiros e mudam sem aviso, então uma
fonte pode parar de funcionar até ser atualizada. A lista de fontes, como
escolher uma com `--source` e as notas de cada uma estão em
[docs/SOURCES.md](docs/SOURCES.md) (em inglês).

Na verificação ao vivo de 2027-01-01, 11 fontes responderam e reproduziram;
Goyabu e Pomfy foram bloqueados por HTTP 403/desafio. A busca por texto do
Pomfy usa o TMDB, tentando `TMDB_API_KEY` primeiro e caindo para uma chave
pública alternativa, e `GOANIME_POMFY_URL` pode apontá-lo para um espelho. Em
redes que o Cloudflare não desafia, `GOANIME_ENABLED_SOURCES=goyabu` ativa o
Goyabu; `GOANIME_CFSOLVE_BIN` é a única forma de optar pelo cfsolve com uma
compilação própria.

## Configuração

O GoAnime não precisa de arquivo de configuração. Algumas variáveis de
ambiente cobrem casos menos comuns:

| Variável                      | Descrição                                                                |
| ----------------------------- | ------------------------------------------------------------------------ |
| `GOANIME_ENABLED_SOURCES`     | Fontes a ativar, separadas por vírgula, como `goyabu`                    |
| `GOANIME_DISABLED_SOURCES`    | Fontes a ignorar, separadas por vírgula                                  |
| `GOANIME_THEME`               | `dark`, `light` ou `auto` (padrão): `auto` pergunta o fundo ao terminal uma vez. Qualquer outro valor é o nome de um [tema de cores](#temas) |
| `GOANIME_LANG`                | `pt-BR` ativa português na interface interativa, da busca à seleção de episódios, reprodução e downloads. O padrão é inglês. |
| `GOANIME_TERMINAL`            | `conhost` mantém o GoAnime no console clássico do Windows em vez de reabri-lo no Windows Terminal |
| `GOANIME_NO_ANIMATION`        | Use `1` para parar o movimento e as transições de todos os temas |
| `GOANIME_PLAIN`               | `1` para o modo simples: sem cores, sem glosas em japonês, só ASCII (igual a `--plain`, `NO_COLOR` ou `TERM=dumb`) |
| `GOANIME_SKIP_INTRO`          | Use `1` para abrir a busca direto e pular a animação do dragão da primeira execução. |
| `GOANIME_JAPANESE`            | `1` sempre mostra as glosas em japonês, `0` sempre esconde; sem ela, o GoAnime mostra onde o terminal tem fonte para elas |
| `GOANIME_HIANIME_AUDIO`       | Áudio do HiAnime: `sub` (padrão) ou `dub`. `--audio` tem prioridade      |
| `GOANIME_MIRURO_AUDIO`        | Áudio do Miruro: `sub` (padrão) ou `dub`. `--audio` tem prioridade       |
| `GOANIME_CFSOLVE_BIN`         | Caminho para seu próprio binário `challenge` do cfsolve; o cfsolve fica desligado sem ela, e cópias antigas na pasta de config ou no `PATH` são ignoradas |
| `GOANIME_STRICT_SOURCE`       | `1` para mostrar um erro em vez de adivinhar uma fonte desconhecida      |
| `GOANIME_ANIMEFIRE_API`       | Endereço da API do AnimeFire                                             |
| `GOANIME_ANIMEDRIVE_URL`      | Endereço da AnimeDrive                                                   |
| `GOANIME_POBREFLIX_URL`       | Endereço do Pobreflix                                                    |
| `GOANIME_POBREFLIX_PLAYER_URL`| Endereço do player com Turnstile (`https://streambetter.lat`)            |
| `GOANIME_STARTFLIX_URL`       | Endereço do StartFlix                                                    |
| `GOANIME_STARTFLIX_PANEL_URL` | Endereço do painel de vídeo do StartFlix                                 |
| `GOANIME_TOPCINE_URL`         | Endereço do TopCine                                                      |
| `GOANIME_POMFY_URL`           | Endereço do Pomfy (`https://pomfy.my`)                                   |
| `TMDB_API_KEY`                | Uma chave do [TMDB](https://www.themoviedb.org/settings/api) para detalhes de filmes, séries e temporadas; o Pomfy tenta usá-la primeiro e depois cai para uma chave pública |
| `OMDB_API_KEY`                | Uma chave do [OMDb](https://www.omdbapi.com/apikey.aspx) para usar no lugar da chave de demonstração compartilhada |

Na tela inicial, pressione `F2` para escolher o idioma da interface. Use as setas e pressione `Enter` para aplicar e salvar. Se `GOANIME_LANG` estiver definido com um idioma compatível, ele tem prioridade na inicialização.

As variáveis de endereço apontam uma fonte para um novo domínio quando o site
muda, sem esperar uma nova versão.

### Temas

O GoAnime desenha todas as telas a partir de um tema de cores. O padrão,
`goanime`, usa a paleta do goanime.online e acompanha um terminal escuro ou
claro. Outros catorze acompanham o programa: `high-contrast`, `dracula`, `nord`,
`gruvbox`, `catppuccin`, `tokyo-night`, `solarized-dark`, `solarized-light`,
`evangelion`, `evangelion-unit01`, `evangelion-unit02`, `evangelion-classic`,
`evangelion-01-classic` e `evangelion-02-classic`. Os três temas
Evangelion (laranja sobre preto, violeta e verde, vermelho e amarelo) também
mudam o layout para uma sala de controle
silenciosa: linhas finas, a busca com moldura, o tempo que falta do episódio
como contagem regressiva da bateria com a taxa de sincronia, e os três MAGI
votando enquanto as fontes respondem. Nada na tela existe só para enfeitar.
Vermelho e faixas de alerta aparecem apenas quando algo falhou, e a contagem
fica vermelha no último décimo do episódio. Um tema seu com um deles como `base`
mantém o layout.

Os três temas `-classic` são as mesmas unidades no layout original, para quem
prefere: faixas de alerta nas linhas, a moldura de monitor em cada tela, a placa
PATTERN BLUE, os monolitos da SEELE, o painel MAGI e os gráficos de sincronia, a
sequência de lançamento na tela de carregamento e as legendas em japonês onde a
fonte as desenha. Usam a paleta do tema silencioso da mesma unidade, com a
segunda cor de destaque de volta.

Todo tema colorido abre suas telas a partir do meio e mostra uma tela de
carregamento enquanto algo é buscado: o nome do que carrega e uma linha fina que
um trecho brilhante percorre, nas cores do próprio tema. Ela não afirma um
progresso que não conhece. Os temas Evangelion se movem um pouco mais: os dois
pontos da contagem piscam, um brilho percorre a barra de sincronia e uma
sequência curta de inicialização toca quando o GoAnime abre (digitar ou apertar
qualquer tecla pula). O movimento usa só cores e texto, então funciona em
qualquer terminal e por SSH. Use `GOANIME_NO_ANIMATION=1` para deixar tudo
parado; o modo simples nunca se move.

Uma só cor de destaque carrega a identidade; a estrutura é cinza e o vermelho é
só para falha. O japonês aparece apenas onde significa algo: a abertura, um
download concluído ou com falha e o cartão de título de um episódio
(`第十九話`). Cada tela tem seu título simples na linha do cabeçalho, os downloads mostram a
porcentagem nos números da contagem com a velocidade e o tempo restante reais, e
as confirmações são janelas do console.

O resumo da série fica visível no terminal entre as telas com o título, o total
de episódios e, quando disponíveis, a fonte e o áudio. Em janelas largas, o
painel acompanha o episódio destacado, numerado como a série escreve os
episódios. Mesmo ao filtrar a lista, a contagem de episódios vistos considera a
série inteira e usa o histórico local.

A tela inicial é silenciosa: o console à esquerda (busca, um emblema com os
anéis do A.T. Field logo abaixo, continuar assistindo, favoritos e buscas recentes) e, em um terminal largo, um
instrumento à direita: a contagem regressiva da bateria do episódio destacado,
ou a hora local quando não há nenhum. Terminais menores mostram só o console, e os muito pequenos a tela inicial comum.

Um tema com uma só paleta a mantém em terminal escuro ou claro; `goanime` e
`high-contrast` têm as duas e acompanham o terminal.

Na tela inicial, pressione `F3` (ou `Ctrl+T`) para abrir a tela de temas. Mover
o destaque aplica aquele tema em toda a tela na hora, sem reiniciar. `Enter`
mantém o tema destacado e o salva para a próxima vez, e `Esc` devolve o tema
anterior. `n` grava uma cópia do tema destacado para você editar, e `r` lê os
seus arquivos de tema de novo. As telas abertas depois usam o mesmo tema. Com
`--plain`, `NO_COLOR` ou `TERM=dumb` não há cores para mudar, então os temas não
têm efeito.

Pela linha de comando:

```bash
goanime --list-themes                          # todos os temas e a pasta dos seus
goanime --theme nord                           # usa um tema nesta execução
goanime --set-theme dracula                    # salva um tema como padrão
goanime --new-theme meu --theme-base nord      # cria um arquivo de tema para editar
```

O tema vem de `--theme`, depois de `GOANIME_THEME` com o nome de um tema, depois
da escolha salva, depois de `goanime`. Um nome que não existe é um erro em
`--theme` e `--set-theme`, e é ignorado com um aviso nos outros dois.

Seus próprios temas são arquivos JSON na pasta `themes` (veja
[Arquivos](#arquivos)). `--new-theme` grava um com todas as cores preenchidas.
Um arquivo também pode partir de um tema embutido com `base` e definir só as
cores que muda:

```json
{
  "version": 1,
  "name": "midnight",
  "description": "Nord com destaque rosa",
  "base": "nord",
  "colors": {
    "accent": "#D6336C",
    "primary": "#F783AC",
    "on_accent": "#FFFFFF"
  }
}
```

| Campo         | Significado                                                                                  |
| ------------- | -------------------------------------------------------------------------------------------- |
| `name`        | Letras minúsculas, dígitos, `-` e `_`, até 32 caracteres. Padrão: o nome do arquivo. Nomes de temas embutidos, `dark`, `light`, `auto`, `default` e `none` já estão em uso. |
| `description` | Aparece ao lado do nome na tela de temas e em `--list-themes`.                               |
| `base`        | Um tema embutido de onde vêm as cores.                                                       |
| `variant`     | `dark` (padrão) ou `light`: a paleta a usar de `base` e se o tema é desenhado como terminal escuro ou claro. |
| `colors`      | Cores como `#RGB` ou `#RRGGBB`. Sem `base`, as quatorze obrigatórias precisam estar definidas. |

As cores obrigatórias são `background`, `text`, `soft`, `muted`, `faint`,
`border`, `raised`, `primary`, `accent`, `on_accent`, `panel`, `panel_text`,
`panel_muted` e `panel_label`. As opcionais, `selected_muted`,
`selected_faint`, `panel_tone`, `panel_track`, `panel_code`,
`panel_code_text` e `alert` (a contagem regressiva do layout Evangelion), são calculadas a partir das outras quando faltam. `accent`
preenche o cabeçalho e a linha destacada, com `on_accent` para o texto sobre
ela, e `panel` é o fundo do painel de detalhes.

Um arquivo que não é JSON válido, tem uma cor desconhecida ou ilegível, ou um
nome inválido é ignorado; o GoAnime diz qual na inicialização e `--list-themes`
o lista. Um tema com cores difíceis de ler (abaixo de 4,5:1 para texto, texto
suave, texto do painel e texto sobre o destaque, ou 3:1 para texto discreto e
os destaques) ainda é carregado e aparece como `contraste baixo` na tela de
temas e como `low contrast` em `--list-themes`.

## Arquivos

| O quê                   | Linux                                   | macOS                                                     | Windows                                       |
| ----------------------- | --------------------------------------- | --------------------------------------------------------- | --------------------------------------------- |
| Histórico               | `~/.local/goanime/tracking/progress.db` | `~/.local/goanime/tracking/progress.db`                   | `%LOCALAPPDATA%\GoAnime\tracking\progress.db` |
| Downloads               | `~/.local/goanime/downloads/`           | `~/.local/goanime/downloads/`                             | `%USERPROFILE%\.local\goanime\downloads\`     |
| Logs de depuração       | `~/.local/share/goanime/logs/`          | `~/Library/Logs/GoAnime/`                                 | `%LOCALAPPDATA%\GoAnime\logs\`                 |
| Shaders do Anime4K      | `~/.config/goanime/anime4k-shaders/`    | `~/Library/Application Support/goanime/anime4k-shaders/`  | `%APPDATA%\goanime\anime4k-shaders\`           |
| Tema escolhido          | `~/.config/goanime/theme.json`          | `~/Library/Application Support/goanime/theme.json`        | `%APPDATA%\goanime\theme.json`                |
| Seus temas              | `~/.config/goanime/themes/`             | `~/Library/Application Support/goanime/themes/`           | `%APPDATA%\goanime\themes\`                   |
| yt-dlp                  | `~/.cache/go-ytdlp/`                    | `~/Library/Caches/go-ytdlp/`                              | `%LOCALAPPDATA%\go-ytdlp\`                      |
| Fonte japonesa          | `~/.local/share/fonts/goanime/`         | —                                                         | —                                             |

No Linux, as pastas dos shaders, dos temas e do yt-dlp seguem `XDG_CONFIG_HOME` e
`XDG_CACHE_HOME` quando estão definidas, e a pasta da fonte segue
`XDG_DATA_HOME`. Apagar o arquivo de histórico zera
todo o progresso. Para desinstalar o GoAnime, remova o executável (ou, com o
instalador do Windows, desinstale pelas Configurações) e apague as pastas
acima de que você não precisa mais.

## Solução de problemas

### A busca da AnimeDrive excede o tempo limite

A AnimeDrive pode demorar mais para responder quando o site está ocupado. A
busca usa todo o prazo da fonte, sem reiniciar uma requisição no limite mais
curto do cliente HTTP. O endereço também fica intermitentemente inacessível em
algumas redes. Se ainda ocorrer timeout, aponte `GOANIME_ANIMEDRIVE_URL` para
um espelho acessível, tente novamente mais tarde ou use `--source` para buscar
em outra fonte. Inclua um log de depuração ao relatar o problema.

### Reportando um problema

Abra um
[relatório de bug](https://github.com/alvarorichard/GoAnime/issues/new?template=bug_report.yml)
e anexe um log de depuração:

1. Rode o mesmo comando de novo adicionando `--debug`, por exemplo
   `goanime --debug "naruto"`, e repita o que você fez até o problema
   acontecer.
2. Ao iniciar, o GoAnime mostra o caminho do arquivo de log. Cada execução
   grava um arquivo novo, chamado `goanime_<data>_<hora>.log`, nesta pasta:

   | Sistema | Pasta                          |
   | ------- | ------------------------------ |
   | Windows | `%LOCALAPPDATA%\GoAnime\logs`  |
   | macOS   | `~/Library/Logs/GoAnime`       |
   | Linux   | `~/.local/share/goanime/logs`  |

3. Anexe o arquivo mais recente à issue, junto com o comando que você usou.
   O log já começa com o seu sistema operacional, o terminal, as versões do
   mpv, yt-dlp e ffmpeg, quais fontes estão ligadas e como cada provider
   respondeu. Senhas, tokens, tickets de uso único e a sua pasta pessoal são
   removidos antes de qualquer gravação, então é seguro anexar como está.

Se o GoAnime travar, ele grava um `crash_<data>_<hora>_<id>.log` na mesma
pasta, sem precisar de `--debug`, e mostra o caminho. Anexe esse arquivo.
[O que é coletado, e o que nunca é](docs/DIAGNOSTICS.md).

O log lista os títulos que você buscou e caminhos do seu computador, que podem
incluir o seu nome de usuário. Leia antes de anexar, se isso for importante
para você.

### O mpv não é encontrado

Confira se `mpv --version` funciona no mesmo terminal em que você roda o
GoAnime. No Windows, abra um terminal novo depois de instalar, para que o
`PATH` atualizado seja carregado.

### Os caracteres japoneses aparecem como quadradinhos

O japonês ao lado de cada título (ゴーアニメ, 探索) é desenhado com as fontes
do terminal. Quando nenhuma delas tem japonês, o GoAnime o esconde em vez de
mostrar quadradinhos:

- **Linux**: o GoAnime instala a GoAnime Glyphs, uma fonte de 11 KB só com
  esses caracteres, em `~/.local/share/fonts/goanime/`. Feche e abra o
  terminal de novo para vê-los. Uma fonte japonesa completa também resolve,
  como `noto-fonts-cjk` no Arch Linux, `fonts-noto-cjk` no Debian e Ubuntu ou
  `google-noto-sans-cjk-fonts` no Fedora.
- **Windows**: o GoAnime se abre no Windows Terminal, que tem fallback de
  fontes. `GOANIME_TERMINAL=conhost` mantém o console clássico, onde o japonês
  continua escondido.
- **Console virtual do Linux** (`TERM=linux`): a fonte dele não tem japonês,
  então continua escondido.

`GOANIME_JAPANESE=1` mostra mesmo assim, `GOANIME_JAPANESE=0` esconde em
todo lugar. A fonte nunca é instalada com `GOANIME_JAPANESE=0` nem no modo
simples.

## Usando o GoAnime como biblioteca

O código de busca e scraping é exposto como um pacote Go público:

```go
client := goanime.NewClient()
results, err := client.SearchAnime("One Piece", nil)
```

A busca cobre todas as fontes. Por enquanto, a lista de episódios e as URLs de
stream só estão disponíveis para resultados do AnimeFire.
O [docs/LIBRARY_USAGE.md](docs/LIBRARY_USAGE.md) explica a API passo a passo, e
o [pkg/goanime/examples](pkg/goanime/examples) tem programas completos.

## Contribuindo

Relatos de bugs, correções e novas fontes são bem-vindos.

A maior parte da manutenção do GoAnime é manter as fontes funcionando conforme
os sites mudam, e esse também é o jeito mais fácil de começar a contribuir: o
[workflow de saúde das fontes](https://github.com/alvarorichard/GoAnime/actions/workflows/source-health.yml)
mostra quais estão falhando, e cada fonte é um pacote independente em
`internal/scraper/providers`. Para adicionar uma nova, siga o
[docs/ADDING_A_SOURCE.md](docs/ADDING_A_SOURCE.md), que usa o Goyabu como
implementação de referência.

Para compilar e testar:

```bash
git clone https://github.com/alvarorichard/GoAnime.git
cd GoAnime
git checkout dev
go build ./cmd/goanime
go test -short ./...
```

O desenvolvimento acontece na branch `dev`. Crie sua branch a partir da `dev`
e abra os pull requests para a `dev`; a `main` só recebe releases. O
[CONTRIBUTING.md](CONTRIBUTING.md) lista as verificações a rodar antes de abrir
um pull request, e o [docs/Development.md](docs/Development.md) cobre o estilo
de código e o restante do fluxo.

## Comunidade

<p align="center">
  <a href="https://matrix.to/#/#goanime:matrix.org"><img src="https://img.shields.io/badge/Entre_no-Matrix-000000?style=for-the-badge&logo=matrix&logoColor=white" alt="Entre na comunidade do GoAnime no Matrix"></a>
</p>

- [Matrix](https://matrix.to/#/#goanime:matrix.org) (`#goanime:matrix.org`), o lugar recomendado para
  dúvidas, sugestões e anúncios de novas versões.
- [GoAnime Mobile](https://github.com/alvarorichard/goanime-mobile), a versão
  para Android.
- [goanime.online](https://goanime.online/), o site do projeto, com uma
  apresentação do GoAnime e instruções de instalação.

## Agradecimentos

O GoAnime se apoia no trabalho destes projetos:

- [mpv](https://mpv.io/) reproduz todos os streams.
- [AniSkip](https://github.com/aniskip) fornece os tempos das aberturas.
- [AniList](https://anilist.co/) e [Jikan](https://jikan.moe/), uma API não
  oficial do MyAnimeList, fornecem os metadados de anime.
- [TMDB](https://www.themoviedb.org/) e [OMDb](https://www.omdbapi.com/)
  fornecem os metadados de filmes e séries.
- [Anime4K](https://github.com/bloc97/Anime4K) fornece o algoritmo e os
  shaders de upscaling.
- [yt-dlp](https://github.com/yt-dlp/yt-dlp) faz parte dos downloads.
- [Bubble Tea](https://github.com/charmbracelet/bubbletea),
  [Huh](https://github.com/charmbracelet/huh) e
  [Lip Gloss](https://github.com/charmbracelet/lipgloss) constroem a interface
  do terminal.
- [Noto Sans CJK](https://github.com/notofonts/noto-cjk) é a origem da
  GoAnime Glyphs, a fonte japonesa que o GoAnime instala no Linux (SIL Open
  Font License).
- [Windows Terminal](https://github.com/microsoft/terminal) é incluído nas
  execuções avulsas no Windows (MIT; o `NOTICE.html` dele vem junto).
- [cfsolve](https://github.com/chris124567/cfsolve) é a origem do perfil de
  navegador licenciado em MIT usado com `GOANIME_CFSOLVE_BIN`.
- [ani-cli](https://github.com/pystardust/ani-cli) inspirou o projeto.

## Aviso legal

O GoAnime não hospeda, envia nem distribui nenhuma mídia. Ele acessa conteúdo
que sites de terceiros disponibilizam publicamente e não tem vínculo com
nenhum deles. Cada usuário é responsável por cumprir as leis do seu país.

## Licença

O GoAnime é distribuído sob a [Licença MIT](LICENSE). Componentes de terceiros,
textos de licença e ofertas de código-fonte (incluindo mpv, Windows Terminal,
Noto Sans CJK e cfsolve) estão em
[THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES). Relatos de segurança: veja
[SECURITY.md](SECURITY.md).
