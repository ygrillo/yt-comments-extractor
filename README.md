# YouTube Comments Extractor

Aplicativo em Go para Linux que extrai comentários públicos de um vídeo do YouTube, incluindo respostas, e salva um arquivo JSON. A janela principal usa GTK 4 por meio do GJS; os demais diálogos usam Zenity.

## Requisitos

- Linux com ambiente gráfico, Zenity, GJS e GTK 4 instalados.
- Go 1.22 ou superior para compilar.
- Conexão com a internet e uma chave da YouTube Data API v3.

Por exemplo, no Debian ou Ubuntu, instale o Zenity com:

```sh
sudo apt update
sudo apt install zenity gjs gir1.2-gtk-4.0
```

Instale o Go seguindo a [documentação oficial](https://go.dev/doc/install). Confirme os requisitos:

```sh
go version
zenity --version
gjs --version
```

## Chave da API

No [Google Cloud Console](https://console.cloud.google.com/), crie ou selecione um projeto, ative a **YouTube Data API v3** em APIs e serviços e crie uma chave de API em Credenciais. Configure restrições adequadas à chave. Na interface, selecione **Save API key** para cadastrar ou substituir a chave. Ela será reutilizada nas próximas extrações. Se não houver chave salva, também é possível fornecê-la pela variável de ambiente abaixo durante a sessão:

```sh
export YOUTUBE_API_KEY='SUA_CHAVE_AQUI'
```

A chave cadastrada fica em texto simples no arquivo de configuração do usuário, com permissões de leitura e escrita somente para o proprietário. Use **Remove saved API key** para removê-la. Não compartilhe a chave nem a adicione ao repositório. Ela é enviada ao Google nas solicitações da API. Se não houver chave salva nem variável de ambiente, a interface pedirá uma chave para aquela extração.

## Compilar e executar

Abra um terminal neste diretório e execute:

```sh
go build -o yt-comments-extractor .
./yt-comments-extractor
```

Para criar o lançador no menu de aplicativos e instalar os ícones para o usuário atual, execute:

```sh
./install-desktop.sh
```

O script compila o programa e instala o lançador e os ícones em `${XDG_DATA_HOME:-$HOME/.local/share}`. Ele usa o caminho atual do repositório: se o projeto for movido, execute o script novamente. A janela principal permanece aberta enquanto os diálogos estão em uso, permitindo identificá-la pelo ícone no GNOME. Para remover o lançador e os ícones instalados:

```sh
app_id=io.github.ygrillo.YTCommentsExtractor
data_dir=${XDG_DATA_HOME:-"$HOME/.local/share"}
rm -f "$data_dir/applications/$app_id.desktop"
for size in 16 24 32 48 64 128 256 512; do
  rm -f "$data_dir/icons/hicolor/${size}x${size}/apps/$app_id.png"
done
rm -f "$data_dir/icons/hicolor/scalable/apps/$app_id.svg"
```

Também é possível executar sem criar um binário permanente:

```sh
go run .
```

Para executar as verificações:

```sh
go test ./...
go vet ./...
```

## Como usar

1. Na janela principal, feche o programa pelo X na barra de título. Para extrair, selecione **Extract comments**, cole o link do vídeo e informe a chave se necessário.
2. A janela de progresso mostra os comentários e respostas já obtidos. A barra indica atividade, sem porcentagem, pois o total não é conhecido antecipadamente. Ao terminar, o aplicativo apresenta as quantidades de comentários, respostas e o total. Em seguida, escolha o nome e o local do JSON. Se uma pasta padrão estiver configurada, o arquivo será salvo automaticamente nela, com o ID do vídeo e a data no nome.
3. Para definir uma pasta padrão, selecione **Choose default output folder**. Para voltar a escolher o local a cada extração, selecione **Clear default output folder**.

São aceitos links `youtube.com/watch`, `youtu.be`, `shorts`, `live` e `embed`, além do próprio ID do vídeo. O JSON contém o ID do vídeo, data UTC da extração, comentários principais e suas respostas, com os campos `snippet` retornados pela API em texto simples.

A pasta padrão e a chave cadastrada são guardadas em `yt-comments-extractor/config.json` no diretório de configuração do usuário (`$XDG_CONFIG_HOME` ou `~/.config`). Para remover toda a configuração, incluindo a chave, execute:

```sh
rm -f "${XDG_CONFIG_HOME:-$HOME/.config}/yt-comments-extractor/config.json"
```

## Limitações

A extração depende do acesso, da disponibilidade e da cota da API do YouTube. Comentários desativados, vídeos inacessíveis e cotas esgotadas podem causar erros. A API expõe apenas os comentários acessíveis à chave; comentários privados, removidos ou retidos para análise não são garantidos. Comentários podem mudar durante a extração, portanto a paginação não representa necessariamente uma fotografia instantânea. Vídeos grandes podem levar tempo e consumir muitas requisições: cada página de comentários e de respostas exige uma chamada. Em caso de erro, nenhum arquivo parcial é salvo. A janela de progresso não oferece cancelamento durante a operação.

Referências: [commentThreads.list](https://developers.google.com/youtube/v3/docs/commentThreads/list), [comments.list](https://developers.google.com/youtube/v3/docs/comments/list) e [cotas da API](https://developers.google.com/youtube/v3/determine_quota_cost).
