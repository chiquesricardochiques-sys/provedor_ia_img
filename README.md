# provador-api

Recebe a **foto** do cliente e a **descrição do corte**, devolve a **foto com o cabelo trocado**.
Não tem banco, não guarda foto (fica só em memória durante a chamada) e não calcula plano nem limite:
quem confere se o salão assinou e quantas imagens restam no mês é o Go principal, **antes** de chamar este serviço.

Cada chamada custa dinheiro, por isso:
- exige `X-API-Key` (só o Go principal deve conhecer; nunca coloque no app ou no site);
- limita chamadas simultâneas (`MAX_CONCURRENT`) e tamanho da foto (`MAX_IMAGE_MB`);
- não deve ser exposto à internet: deixe acessível só para o Go principal (rede interna / firewall).

## Rodar

    cp .env.example .env      # preencha PROVADOR_API_KEYS e GEMINI_API_KEY
    # o serviço lê o arquivo .env sozinho (na pasta onde você roda)
    go run ./cmd/provador-api

## POST /v1/provar

Header: `X-API-Key: <chave>`

Campos:
| campo | obrigatório | |
|---|---|---|
| `foto` (multipart) ou `foto_base64` (JSON) | sim | JPEG, PNG ou WebP, até `MAX_IMAGE_MB` |
| `descricao` | sim | descrição do corte, até 300 letras |
| `qualidade` | não | `economica`, `padrao` (padrão) ou `alta` |

Qualidade → modelo do Google (configurável no `.env`):
- `economica` → Nano Banana 2 Lite (mais barato e rápido)
- `padrao` → Nano Banana 2
- `alta` → Nano Banana Pro (mais caro; deve segurar melhor o rosto)

Exemplos:

    # multipart: responde com a imagem direto (Content-Type image/png)
    curl -X POST http://localhost:8300/v1/provar \
      -H "X-API-Key: $CHAVE" \
      -F foto=@cliente.jpg -F "descricao=degradê baixo com topete" -F qualidade=padrao \
      -o resultado.png

    # JSON: responde {"success":true,"data":{"imagem_base64":"...","mime_type":"image/png","qualidade":"padrao"}}
    curl -X POST http://localhost:8300/v1/provar -H "X-API-Key: $CHAVE" \
      -H "Content-Type: application/json" \
      -d '{"foto_base64":"...","descricao":"mullet curto","qualidade":"economica"}'

Erros (`{"success":false,"message":"..."}`): 400 dados inválidos, 401 chave, 413 foto grande, 415 formato,
422 não deu para aplicar o corte (sem pessoa na foto / bloqueado), 503 ocupado (tente de novo; vem `Retry-After`),
502 falha no Google.

## Observações
- A imagem gerada traz marca d'água invisível SynthID do Google.
- O texto da descrição é tratado só como descrição de penteado; instruções escondidas nele são ignoradas pelo prompt, mas não confie nisso como segurança: o controle de acesso é a chave.
- Foto de rosto é dado pessoal (LGPD): avise o cliente que a foto não é guardada. Este serviço não grava nada e não loga a foto.
- Teste: `go test ./...`
