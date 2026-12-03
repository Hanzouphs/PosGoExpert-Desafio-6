# Teste de carga HTTP

CLI em Go que dispara um número exato de requisições GET contra uma URL, limita quantas ficam em andamento ao mesmo tempo e imprime um relatório no console.

## Parâmetros

| Flag | Significado |
| --- | --- |
| `--url` | URL absoluta `http` ou `https` do serviço |
| `--requests` | Total de requisições. Precisa ser maior que zero |
| `--concurrency` | Quantidade de chamadas simultâneas. Precisa ser maior que zero |

Os dois formatos funcionam: `--url=http://google.com` e `--url http://google.com`.

Se `--concurrency` for maior que `--requests`, o programa sobe no máximo uma goroutine por requisição. O total executado continua igual a `--requests`.

Cada chamada espera no máximo 30 segundos. Esse prazo não é um parâmetro: a lista de flags fica a do enunciado.

Redirects são seguidos, até o limite de 10 da biblioteca padrão. O relatório usa o status final. `http://google.com` costuma aparecer como 200.

Timeout, DNS, conexão recusada e excesso de redirects entram em `Erros de rede`. A tentativa conta no total e não recebe um código HTTP inventado. O processo ainda imprime o relatório e termina com sucesso, porque o teste foi concluído.

## Relatório

A saída padrão recebe o relatório. O tempo é o relógio de parede do teste, no formato de duração do Go (`1.234s`, `200ms`).

```text
Tempo total: 1.234s
Requests realizados: 1000
HTTP 200: 980

Outros status HTTP:
  404: 15
  500: 5

Erros de rede: 0
```

`HTTP 200` conta só o status 200. Um 201, por exemplo, aparece em `Outros status HTTP`. Os demais códigos saem em ordem numérica. Se não houver outro status, a seção mostra `nenhum`.

Mensagens de parâmetro inválido vão para a saída de erro.

| Código | Quando |
| --- | --- |
| 0 | O relatório foi impresso |
| 1 | Falha interna ao executar o teste ou ao escrever o relatório |
| 2 | Parâmetro ausente ou inválido |

## Executar com Docker

É preciso ter Docker.

Na raiz do projeto:

```bash
docker build -t posgoexpert-desafio-6 .
docker run --rm posgoexpert-desafio-6 --url=http://google.com --requests=1000 --concurrency=10
```

O binário é o `ENTRYPOINT` da imagem. Os parâmetros do `docker run` são entregues ao programa. Com `CMD`, esses parâmetros substituiriam o binário.

A imagem de runtime inclui os certificados da autoridade certificadora, porque o destino pode redirecionar de HTTP para HTTPS.

## Executar com Go

Requisito: Go 1.25.6.

```bash
go run ./cmd/loadtester --url=http://google.com --requests=1000 --concurrency=10
```

## Testes

A suíte sobe servidores HTTP locais ou substitui o cliente. Não depende da internet.

```bash
go test ./...
```

## Estrutura

```text
cmd/loadtester/main.go        flags, cliente HTTP e códigos de saída
internal/loadtest/runner.go   pool de workers e contagem exata
internal/loadtest/report.go   texto do relatório
```

O runner depende da interface `Doer`:

```go
type Doer interface {
    Do(req *http.Request) (*http.Response, error)
}
```

`*http.Client` é a implementação usada pelo comando. Ela aplica o timeout, o pool de conexões e os redirects. Os testes passam outro `Doer`, então a regra de contagem não precisa da rede. Para trocar o transporte, passe outra implementação para `loadtest.Run` em `cmd/loadtester/main.go`.
