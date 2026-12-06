# LogAnalyzer

LogAnalyzer 0.1.0 é um aplicativo desktop para investigar arquivos de log locais no Windows x64. Ele reúne arquivos de aplicações e servidores, mostra a distribuição das ocorrências e permite chegar ao registro original a partir de uma busca ou filtro. O aplicativo funciona localmente, sem serviços externos.

![Dashboard do LogAnalyzer com dados fictícios](docs/dashboard.png)

[Explorador](docs/explorador.png) · [Registro original](docs/registro.png) · [Análise de padrões](docs/padroes.png)

## Instalação e uso

Extraia a distribuição portátil e abra **LogAnalyzer.exe**. O ZIP acompanha um arquivo SHA-256. Para conferir a integridade, execute `Get-FileHash -Algorithm SHA256 LogAnalyzer-0.1.0-windows-x64.zip` no PowerShell e compare o resultado com o valor do arquivo `.sha256`.

1. Adicione os arquivos que quer analisar. Repita **Adicionar arquivo** para montar uma seleção com múltiplas origens.
2. Selecione **Automático** para detectar o formato de cada linha ou escolha um parser para a seleção inteira.
3. Clique em **Analisar**. A barra compara bytes processados com os tamanhos informados pelo sistema no início da operação.
4. No **Explorador**, procure texto ou use uma expressão como `timeout|connection refused`. Combine severidade, arquivo e período. O fim do período é exclusivo. Datas sem hora representam meia-noite UTC. Clique em uma linha para visualizar ou copiar o registro.
5. Em **Relatórios**, exporte o resumo ou o conjunto que corresponde aos filtros aplicados, em CSV ou JSON. O resumo inclui severidade, recorrências e desempenho.

O **Dashboard** apresenta a distribuição de severidade, os eventos por minuto e estatísticas da importação. A aba **Padrões** mostra recorrências, picos, códigos HTTP e ocorrências compatíveis com timeout ou falha de conexão. Esses indicadores descrevem o conteúdo observado. Interprete-os no contexto do sistema investigado.

## Formatos de entrada

| Formato | Exemplo fictício |
| --- | --- |
| Texto com timestamp e severidade | `2026-12-06T12:00:00Z WARN connection refused` |
| JSON Lines | `{"timestamp":"2026-12-06T12:00:00Z","level":"ERROR","message":"timeout"}` |
| Acesso HTTP comum | `192.0.2.10 - - [06/Dec/2026:12:00:00 +0000] "GET /status HTTP/1.1" 503 256` |

O seletor aceita `.log`, `.txt`, `.jsonl` e `.ndjson`. Os níveis são TRACE, DEBUG, INFO, WARN, ERROR, FATAL e Desconhecido. Em logs de acesso, respostas 4xx são WARN, 5xx são ERROR e as demais são INFO. Timestamps válidos são convertidos para UTC. Registros sem timestamp ficam fora dos gráficos temporais e dos filtros de período. Linhas não reconhecidas continuam disponíveis no explorador, com indicação do problema.

## Arquitetura

| Componente | Responsabilidade |
| --- | --- |
| `cmd/loganalyzer`, `internal/ui` | App Fyne, navegação, temas e atualização da interface na thread gráfica |
| `internal/parser`, `internal/pipeline` | Detecção, classificação, leitura em streaming, workers e cancelamento |
| `internal/storage`, `internal/search` | Registros temporários, índice de offsets, paginação e filtros |
| `internal/analyzer`, `internal/export` | Agregações, regras determinísticas, CSV e JSON |
| `assets`, `scripts`, `benchmarks` | Identidade visual, empacotamento e medições reproduzíveis |

A importação percorre os arquivos na ordem da seleção. Com um worker, o caminho é sequencial. Com mais de um, a leitura alimenta um pool de parsing limitado a oito workers e aos processadores lógicos disponíveis. Uma janela de até duas linhas por worker limita os registros em trânsito, inclusive quando um resultado precisa esperar por uma linha anterior. O gravador ordena os registros pela posição original e grava em buffers de tamanho fixo.

O armazenamento usa um arquivo temporário de registros e outro com um índice de 12 bytes por registro. A busca percorre o armazenamento em ordem de importação ou na ordem inversa e mantém somente a página atual em memória. O tamanho em disco cresce com os dados e pode superar o dos arquivos originais. O aplicativo remove o armazenamento ao substituir o resultado, cancelar uma importação ou fechar normalmente.

Mensagens e erros são agrupados por texto em minúsculas, espaços normalizados e uma prévia de até 256 bytes. As agregações de mensagens, erros e minutos acompanham até 4.096 grupos de cada tipo e contam ocorrências que ficaram fora do limite. Os picos são minutos com pelo menos dois registros e frequência de pelo menos duas vezes a média dos minutos com eventos agrupados.

## Compilação e testes

Use Go 1.27.4 e o MSYS2 CLANG64 com Clang e `windres` no PATH. O driver gráfico deve oferecer suporte a OpenGL. A interface utiliza Fyne 2.8.4.

```powershell
$env:CC = 'clang'
go test ./...
go vet ./...
go test -race ./...
go mod verify
go install golang.org/x/vuln/cmd/govulncheck@latest
govulncheck ./...
powershell -ExecutionPolicy Bypass -File scripts/package.ps1
powershell -ExecutionPolicy Bypass -File scripts/shortcut.ps1
```

O empacotamento cria o executável gráfico com ícone ICO multirresolução, as notificações de licença, o ZIP e o SHA-256 em `dist/`. O script de atalho usa a pasta de área de trabalho informada pelo Windows.

Na validação em Windows 11 x64, passaram `go test`, `go vet`, `go test -race` e `go mod verify`. Os testes cobrem parsing, arquivos vazios, linhas extensas, codificação inválida, busca, período, cancelamento, agregações, proteção de fórmulas e exportação. A abertura pelo atalho, a busca e a visualização de registros fictícios foram verificadas no ambiente gráfico real.

## Desempenho

```powershell
New-Item -ItemType Directory -Force bench-data
go build -o bench-data/bench.exe ./benchmarks
.\bench-data\bench.exe -generate 10000000 -file bench-data/10.txt
.\bench-data\bench.exe -workers 1 -file bench-data/10.txt
.\bench-data\bench.exe -workers 4 -file bench-data/10.txt
go test ./internal/parser -run '^$' -bench BenchmarkParse -benchmem -count 3
```

<!-- benchmark-results -->

## Segurança, privacidade e limites

- A entrada é aberta somente para leitura e o conteúdo é tratado como dados. O aplicativo não executa comandos, envia telemetria, nem transmite arquivos.
- O armazenamento temporário usa o diretório temporário do usuário e não aplica criptografia própria. Um encerramento forçado pode deixar arquivos para remoção manual. A busca usa disco e pode demorar em conjuntos grandes.
- A entrada deve ser UTF-8. Bytes inválidos são sinalizados e representados em hexadecimal. Linhas acima de 1 MiB mantêm uma prévia sinalizada e uma referência ao arquivo e à linha originais.
- A proteção de CSV insere um apóstrofo antes de campos que possam ser interpretados como fórmulas. A ocultação opcional cobre caminhos de origem, e-mails, IPv4 e alguns formatos de credenciais. Revise os arquivos exportados antes de compartilhá-los.
- As análises e a seleção de arquivos pertencem à sessão atual. A preferência de tema é armazenada localmente pelo Fyne.

O `govulncheck` inicialmente sinalizou GO-2026-4815, GO-2026-5032, GO-2026-5062 e GO-2026-5066, em rotinas TIFF de `golang.org/x/image` alcançáveis pelo Fyne. A entrada de logs passa pelos parsers de texto, mas a biblioteca gráfica contém o decodificador. O módulo foi atualizado para v0.48.0 e o novo exame da árvore Go terminou sem apontamentos.

O binário usa GLFW 3.4.0 incorporado pelo binding Go e foi gerado com Clang 22.1.8, runtime do MinGW-w64 e UCRT. A inspeção da tabela de importação PE indicou somente bibliotecas do Windows. A consulta aos avisos públicos do GLFW e do LLVM não identificou apontamentos aplicáveis ao pacote. Os avisos de redistribuição e atribuição do GLFW (zlib/libpng), do MinGW-w64, do compiler-rt e das fontes incorporadas acompanham o ZIP. [Licença do GLFW](https://www.glfw.org/license.html) · [Avisos do GLFW](https://github.com/glfw/glfw/security) · [Avisos do LLVM](https://github.com/llvm/llvm-project/security) · [Ambientes do MSYS2](https://www.msys2.org/docs/environments/)

## Licença e autor

Licença MIT. Copyright © 2026 Mateus Henrique Bueno de Carvalho, estudante de Engenharia de Software na UniEVANGÉLICA.

[GitHub](https://github.com/MateusBueno2034) · [Portfólio](https://mateusbueno2034.github.io/mateus-portfolio/)
