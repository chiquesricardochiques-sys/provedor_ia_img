// gerar-estilos cria, uma por uma, a imagem de exemplo de cada estilo do provador
// usando a mesma chave do Google (GEMINI_API_KEY) e o mesmo cliente da API.
//
// Cada arquivo sai com o NOME DO ESTILO (o mesmo id usado no site), por exemplo
// degrade-baixo.jpg, barba-cheia.jpg, sob-grossa.jpg. É só copiar a pasta
// de saída para public/img/estilos do site.
//
//	go run ./cmd/gerar-estilos                 gera todas as que faltam
//	go run ./cmd/gerar-estilos -lista          só lista os nomes e prompts (não gasta nada)
//	go run ./cmd/gerar-estilos -so degrade-baixo,social
//	go run ./cmd/gerar-estilos -refazer        gera de novo, mesmo as que já existem
package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	_ "image/png"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ricardo-platform/provador-api/internal/config"
	"github.com/ricardo-platform/provador-api/internal/gemini"
)

type estilo struct {
	ID     string
	Prompt string // o que muda na imagem (em inglês, vai para a IA)
}

const (
	homem  = "Brazilian man in his late 20s"
	mulher = "Brazilian woman in her late 20s"
)

func retrato(quem, detalhe string) string {
	return "Professional studio portrait photograph, front view, head and shoulders, of a " + quem + " " + detalhe +
		". Plain neutral dark gray background, soft studio lighting, realistic skin, sharp focus, " +
		"4:3 landscape framing with the head centered. Hair salon catalog photo. No text, no watermark."
}

func corte(en string) string  { return retrato(homem, "with this haircut: "+en) }
func corteF(en string) string { return retrato(mulher, "with this haircut: "+en) }
func cor(en string) string {
	return retrato(homem, "with short-to-medium length hair, hair color: "+en+" (clearly visible)")
}
func barba(en string) string {
	return retrato(homem, "with short neat dark hair and this beard style: "+en)
}
func sob(en string) string {
	return "Close-up studio photograph of a person's face from forehead to nose, showing both eyes and the eyebrows clearly, eyebrow style: " +
		en + ". Plain neutral dark gray background, soft lighting, realistic skin, sharp focus, 4:3 landscape framing. No text, no watermark."
}

// Mesma lista (mesmos ids) de src/utils/estilosProvador.js do site.
var estilos = []estilo{
	{"degrade-baixo", corte("low fade with short textured top")},
	{"degrade-medio", corte("mid fade with short textured top")},
	{"degrade-alto", corte("high skin fade with longer top")},
	{"social", corte("classic short side part, neat and tapered")},
	{"undercut", corte("undercut with long swept-back top")},
	{"topete", corte("pompadour with volume at the front and faded sides")},
	{"navalhado", corte("razor-sharp skin fade with defined hairline")},
	{"americano", corte("crew cut, short and tapered")},
	{"maquina", corte("buzz cut, very short")},
	{"cacheado", corte("defined natural curls, medium length")},
	{"chanel", corteF("chin-length straight bob")},
	{"camadas", corteF("long layered hair")},
	{"franja", corteF("shoulder-length hair with curtain bangs")},

	{"cor-preto", cor("natural jet black")},
	{"cor-castanho", cor("chestnut brown")},
	{"cor-loiro", cor("golden blonde")},
	{"cor-platinado", cor("platinum blonde")},
	{"cor-ruivo", cor("copper red")},
	{"cor-grisalho", cor("silver grey")},
	{"cor-luzes", cor("dark brown with light blonde highlights")},

	{"sob-natural", sob("natural, cleaned up")},
	{"sob-fina", sob("thin")},
	{"sob-grossa", sob("thick and full")},
	{"sob-arqueada", sob("arched")},
	{"sob-reta", sob("straight")},
	{"sob-risco", sob("with a small shaved slit in the eyebrow")},

	{"barba-cheia", barba("full beard")},
	{"barba-curta", barba("short trimmed beard")},
	{"barba-desenhada", barba("sharp lined-up beard")},
	{"barba-degrade", barba("faded beard blending into the sideburns")},
	{"barba-cavanhaque", barba("goatee")},
	{"barba-bigode", barba("mustache only, rest of the face shaved")},
}

func main() {
	var (
		saida   = flag.String("saida", "estilos-gerados", "pasta onde as imagens são salvas")
		qual    = flag.String("qualidade", "padrao", "economica, padrao ou alta")
		so      = flag.String("so", "", "gerar só estes ids, separados por vírgula")
		refazer = flag.Bool("refazer", false, "gerar de novo mesmo as que já existem")
		lista   = flag.Bool("lista", false, "só listar (não chama o Google, não gasta)")
		largura = flag.Int("largura", 480, "largura final em pixels")
		pausa   = flag.Duration("pausa", 3*time.Second, "espera entre uma imagem e outra")
	)
	flag.Parse()

	config.CarregarDotenv(".env")

	escolhidos := estilos
	if *so != "" {
		quer := map[string]bool{}
		for _, id := range strings.Split(*so, ",") {
			quer[strings.TrimSpace(id)] = true
		}
		escolhidos = nil
		for _, e := range estilos {
			if quer[e.ID] {
				escolhidos = append(escolhidos, e)
				delete(quer, e.ID)
			}
		}
		for id := range quer {
			log.Printf("id desconhecido: %s", id)
		}
	}

	if *lista {
		for _, e := range escolhidos {
			fmt.Printf("%s.jpg\n    %s\n", e.ID, e.Prompt)
		}
		fmt.Printf("\n%d imagens.\n", len(escolhidos))
		return
	}

	chave := strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
	if chave == "" {
		log.Fatal("GEMINI_API_KEY vazia: coloque a chave do Google no .env (nesta pasta).")
	}
	modelos := map[string]string{
		"economica": envOu("GEMINI_MODEL_ECONOMICA", "gemini-3.1-flash-lite-image"),
		"padrao":    envOu("GEMINI_MODEL_PADRAO", "gemini-3.1-flash-image"),
		"alta":      envOu("GEMINI_MODEL_ALTA", "gemini-3-pro-image"),
	}
	modelo, ok := modelos[*qual]
	if !ok {
		log.Fatalf("qualidade inválida %q (use economica, padrao ou alta)", *qual)
	}
	base := envOu("GEMINI_BASE_URL", "https://generativelanguage.googleapis.com/v1beta")

	if err := os.MkdirAll(*saida, 0o755); err != nil {
		log.Fatal(err)
	}

	cli := gemini.New(base, chave, 120*time.Second)
	fmt.Printf("Modelo: %s | pasta: %s | %d estilos\n\n", modelo, *saida, len(escolhidos))

	feitas, puladas, falhas := 0, 0, []string{}
	for i, e := range escolhidos {
		destino := filepath.Join(*saida, e.ID+".jpg")
		if _, err := os.Stat(destino); err == nil && !*refazer {
			fmt.Printf("[%d/%d] %s.jpg já existe, pulando\n", i+1, len(escolhidos), e.ID)
			puladas++
			continue
		}

		fmt.Printf("[%d/%d] gerando %s.jpg ... ", i+1, len(escolhidos), e.ID)
		img, err := gerar(cli, modelo, e.Prompt)
		if err != nil {
			fmt.Printf("FALHOU: %v\n", err)
			falhas = append(falhas, e.ID)
			time.Sleep(*pausa)
			continue
		}

		dados, err := paraJPEG(img, *largura)
		if err != nil {
			fmt.Printf("FALHOU: %v\n", err)
			falhas = append(falhas, e.ID)
			continue
		}
		if err := os.WriteFile(destino, dados, 0o644); err != nil {
			log.Fatal(err)
		}
		fmt.Printf("ok (%d KB)\n", len(dados)/1024)
		feitas++
		time.Sleep(*pausa)
	}

	fmt.Printf("\nPronto: %d geradas, %d puladas, %d com falha.\n", feitas, puladas, len(falhas))
	if len(falhas) > 0 {
		fmt.Printf("Para tentar de novo só as que falharam:\n  go run ./cmd/gerar-estilos -so %s\n", strings.Join(falhas, ","))
	}
	fmt.Printf("Copie os arquivos de %q para public/img/estilos do site.\n", *saida)
}

func gerar(cli *gemini.Client, modelo, prompt string) ([]byte, error) {
	var ultimo error
	for tentativa := 1; tentativa <= 3; tentativa++ {
		ctx, cancel := context.WithTimeout(context.Background(), 130*time.Second)
		img, _, err := cli.GerarImagem(ctx, modelo, prompt)
		cancel()
		if err == nil {
			return img, nil
		}
		ultimo = err
		if errors.Is(err, gemini.ErrOcupado) {
			time.Sleep(time.Duration(tentativa) * 8 * time.Second)
			continue
		}
		break
	}
	return nil, ultimo
}

// paraJPEG converte (PNG/JPEG) para JPEG e reduz para a largura pedida.
func paraJPEG(bruto []byte, largura int) ([]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(bruto))
	if err != nil {
		return nil, fmt.Errorf("imagem em formato não suportado: %w", err)
	}
	b := src.Bounds()
	if largura > 0 && b.Dx() > largura {
		alt := b.Dy() * largura / b.Dx()
		dst := image.NewRGBA(image.Rect(0, 0, largura, alt))
		reduzir(dst, src)
		src = dst
	} else {
		dst := image.NewRGBA(b)
		draw.Draw(dst, b, src, b.Min, draw.Src)
		src = dst
	}
	var out bytes.Buffer
	if err := jpeg.Encode(&out, src, &jpeg.Options{Quality: 82}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// reduzir faz a média dos pixels de origem (box filter) para cada pixel de destino.
func reduzir(dst *image.RGBA, src image.Image) {
	sb, db := src.Bounds(), dst.Bounds()
	for y := 0; y < db.Dy(); y++ {
		y0 := sb.Min.Y + y*sb.Dy()/db.Dy()
		y1 := sb.Min.Y + (y+1)*sb.Dy()/db.Dy()
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < db.Dx(); x++ {
			x0 := sb.Min.X + x*sb.Dx()/db.Dx()
			x1 := sb.Min.X + (x+1)*sb.Dx()/db.Dx()
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var r, g, bl, n uint64
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					cr, cg, cb, _ := src.At(xx, yy).RGBA()
					r += uint64(cr)
					g += uint64(cg)
					bl += uint64(cb)
					n++
				}
			}
			i := dst.PixOffset(x, y)
			dst.Pix[i], dst.Pix[i+1], dst.Pix[i+2], dst.Pix[i+3] = uint8(r/n>>8), uint8(g/n>>8), uint8(bl/n>>8), 255
		}
	}
}

func envOu(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}
