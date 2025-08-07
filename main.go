package main

import (
	"context"
	"log"

	"github.com/gofiber/fiber/v2"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	otelmongo "go.opentelemetry.io/contrib/instrumentation/go.mongodb.org/mongo-driver/mongo/otelmongo"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.12.0"
	"go.opentelemetry.io/otel/trace"
)

type User struct {
	ID    primitive.ObjectID `bson:"_id,omitempty" json:"id,omitempty"`
	Name  string             `bson:"name" json:"name"`
	Email string             `bson:"email" json:"email"`
}

var collection *mongo.Collection
var tracer trace.Tracer

func initTracer() (*sdktrace.TracerProvider, error) {
	ctx := context.Background()

	exporter, err := otlptracegrpc.New(ctx,
		otlptracegrpc.WithEndpoint("otel-collector:4317"),
		otlptracegrpc.WithInsecure(), // Sem TLS, pois collector usa conexão insegura
	)
	if err != nil {
		return nil, err
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(resource.NewWithAttributes(
			semconv.SchemaURL,
			semconv.ServiceNameKey.String("crud-service"),
		)),
	)

	otel.SetTracerProvider(tp)
	tracer = tp.Tracer("crud-service")

	return tp, nil
}

func main() {
	ctx := context.Background()

	tp, err := initTracer()
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		if err := tp.Shutdown(ctx); err != nil {
			log.Fatal(err)
		}
	}()

	client, err := mongo.Connect(ctx, options.Client().
		ApplyURI("mongodb://mongo:27017").
		SetMonitor(otelmongo.NewMonitor()))
	if err != nil {
		log.Fatal(err)
	}
	collection = client.Database("tracingdb").Collection("users")

	app := fiber.New()

	// Middleware simples para iniciar span da requisição HTTP
	app.Use(func(c *fiber.Ctx) error {
		ctx, span := tracer.Start(c.Context(), c.Method()+" "+c.Path())
		defer span.End()

		c.SetUserContext(ctx)
		return c.Next()
	})

	app.Get("/users", getUsers)
	app.Post("/users", createUser)

	log.Fatal(app.Listen(":3000"))
}

func getUsers(c *fiber.Ctx) error {
	ctx := c.UserContext()
	cursor, err := collection.Find(ctx, bson.M{})
	if err != nil {
		return c.Status(500).SendString(err.Error())
	}
	defer cursor.Close(ctx)

	var users []User
	if err := cursor.All(ctx, &users); err != nil {
		return c.Status(500).SendString(err.Error())
	}
	return c.JSON(users)
}

func createUser(c *fiber.Ctx) error {
	ctx := c.UserContext()
	var user User
	if err := c.BodyParser(&user); err != nil {
		return c.Status(400).SendString(err.Error())
	}
	_, err := collection.InsertOne(ctx, user)
	if err != nil {
		return c.Status(500).SendString(err.Error())
	}
	return c.JSON(user)
}
