FROM golang:1.24

WORKDIR /app

#copia os arquivos de dependência
COPY go.mod go.sum ./

#baixa todas as dependências
RUN go mod download

#realiza cópia da aplicação
COPY . .

#compila o binário da aplicação
RUN go build -o main .

#comando para rodar o binário
CMD ["./main"]
