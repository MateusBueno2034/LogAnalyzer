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

O seletor aceita `.log`, `.txt`, `.jsonl` e `.ndjson`. Os níveis são TRACE, DEBUG, INFO, WARN, ERROR, FATAL e Desconhecido. Em logs de acesso, respostas 4xx são WARN, 5xx são ERROR e as demais são INFO. Timestamps válidos são convertidos para UTC e horários sem fuso explícito são interpretados em UTC. Registros sem timestamp ficam fora dos gráficos temporais e dos filtros de período. Linhas não reconhecidas continuam disponíveis no explorador, com indicação do problema.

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

Na validação em Windows 11 x64, passaram `go test`, `go vet`, `go test -race` e `go mod verify`. Os testes cobrem parsing, arquivos vazios, linhas extensas, codificação inválida, busca, período, cancelamento, agregações, proteção de fórmulas e exportação. No ambiente gráfico, foram verificadas a abertura pelo atalho, a execução do binário extraído do ZIP, a busca, a visualização de registros fictícios e o fechamento durante uma importação.

## Desempenho

```powershell
New-Item -ItemType Directory -Force bench-data
go build -o bench-data/bench.exe ./benchmarks
.\bench-data\bench.exe -generate 10000000 -file bench-data/10.txt
.\bench-data\bench.exe -workers 1 -file bench-data/10.txt
.\bench-data\bench.exe -workers 4 -file bench-data/10.txt
go test ./internal/parser -run '^$' -bench BenchmarkParse -benchmem -count 3
```

Medições em 6 de dezembro de 2026 no Windows 11 x64, com AMD Ryzen 7 7735HS (8 núcleos, 16 processadores lógicos), 30,34 GiB de RAM disponíveis ao sistema e SSD NVMe. O gerador produz uma mistura determinística de texto, JSON Lines e HTTP. Os arquivos tiveram 10.000.010, 100.000.031 e 1.000.000.053 bytes, respectivamente.

Cada medição iniciou um processo novo e executou a importação completa, com escrita do índice temporário e agregação. A duração exclui geração, inicialização da interface e remoção do índice. O tempo na tabela é a mediana e a taxa é calculada a partir dele. A memória indica o maior pico de working set registrado pelo Windows nas repetições. O ambiente foi compartilhado com compilações e validações ocasionais, com cache de disco sem controle.

| Entrada | Workers | Repetições | Mediana (s) | Registros/s | Pico (MiB) |
| --- | ---: | ---: | ---: | ---: | ---: |
| 10 MB | 1 | 3 | 1,025 | 152.300 | 14,65 |
| 10 MB | 2 | 3 | 1,197 | 130.487 | 15,55 |
| 10 MB | 4 | 3 | 0,969 | 161.098 | 15,99 |
| 10 MB | 8 | 3 | 0,982 | 158.962 | 16,23 |
| 100 MB | 1 | 3 | 13,405 | 116.481 | 15,16 |
| 100 MB | 2 | 3 | 16,143 | 96.725 | 16,09 |
| 100 MB | 4 | 3 | 12,792 | 122.061 | 16,30 |
| 100 MB | 8 | 3 | 12,616 | 123.765 | 16,45 |
| 1 GB | 1 | 2 | 141,230 | 110.558 | 16,10 |
| 1 GB | 4 | 2 | 127,694 | 122.278 | 17,07 |

Quatro workers deram a maior taxa pelo tempo mediano para 10 MB e processaram cerca de 10,6% mais registros por segundo do que o modo sequencial em 1 GB. Em 100 MB, oito workers tiveram a maior taxa pelo tempo mediano, com diferença pequena em relação a quatro. Dois workers ficaram abaixo do sequencial em 10 e 100 MB. O arquivo de 1 GB continha 15.614.184 registros, e o maior pico observado entre todas as configurações foi 17,07 MiB.

No microbenchmark nativo de parsing, a mediana de três execuções foi de 2.688 ns/op para texto, 7.092 ns/op para JSON Lines e 5.401 ns/op para HTTP. Cada caso realizou, respectivamente, 3, 48 e 15 alocações por operação.

## Segurança, privacidade e limites

- A entrada é aberta somente para leitura e o conteúdo é tratado como dados. O aplicativo não executa comandos, envia telemetria, nem transmite arquivos.
- O armazenamento temporário usa o diretório temporário do usuário. No Windows, os arquivos têm permissões explícitas para a conta atual e o sistema. O Windows remove os arquivos de dados e de índice ao fechar seus identificadores, inclusive quando o processo é encerrado à força. Nesse caso, o diretório vazio pode permanecer. A aplicação não varre o diretório temporário na inicialização. Resíduos de builds anteriores exigem identificação e remoção manual. O armazenamento não aplica criptografia própria nem apagamento forense. A busca usa disco e pode demorar em conjuntos grandes.
- A entrada deve ser UTF-8. Bytes inválidos são sinalizados e representados em hexadecimal. Linhas acima de 1 MiB mantêm uma prévia sinalizada e uma referência ao arquivo e à linha originais.
- A proteção de CSV insere um apóstrofo antes de campos que possam ser interpretados como fórmulas. A ocultação opcional cobre caminhos de origem, e-mails, IPv4 e alguns formatos de credenciais. Revise os arquivos exportados antes de compartilhá-los.
- As análises e a seleção de arquivos pertencem à sessão atual. A preferência de tema é armazenada localmente pelo Fyne.

O `govulncheck` inicialmente sinalizou GO-2026-4815, GO-2026-5032, GO-2026-5062 e GO-2026-5066 em rotinas TIFF alcançáveis pelo Fyne. Esse primeiro exame também indicou 11 vulnerabilidades em pacotes importados e 16 em módulos requeridos, sem chamadas alcançáveis identificadas. O aplicativo processa a entrada pelos parsers de texto e usa a biblioteca gráfica que contém o decodificador TIFF. Foram atualizados `golang.org/x/image` (v0.48.0), `x/net`, `x/sys` e `x/text`. O novo exame da árvore Go e do executável terminou sem apontamentos.

O binário usa GLFW 3.4.0 incorporado pelo binding Go e foi gerado com Clang 22.1.8, runtime do MinGW-w64 e UCRT. A inspeção da tabela de importação PE indicou somente bibliotecas do Windows. A consulta aos avisos públicos do GLFW e do LLVM não identificou apontamentos aplicáveis ao pacote. Os avisos de redistribuição e atribuição do GLFW (zlib/libpng), do MinGW-w64, do compiler-rt e das fontes incorporadas acompanham o ZIP. [Licença do GLFW](https://www.glfw.org/license.html) · [Avisos do GLFW](https://github.com/glfw/glfw/security) · [Avisos do LLVM](https://github.com/llvm/llvm-project/security) · [Ambientes do MSYS2](https://www.msys2.org/docs/environments/)

## Licença e autor

Licença MIT. Copyright © 2026 Mateus Henrique Bueno de Carvalho, estudante de Engenharia de Software na UniEVANGÉLICA.

[GitHub](https://github.com/MateusBueno2034) · [Portfólio](https://mateusbueno2034.github.io/mateus-portfolio/)
