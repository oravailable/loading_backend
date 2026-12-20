package main

import (
	"flag"
	"log"
	"os"

	"containerships/internal/api"
	"containerships/internal/app/repository"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	preview := flag.Bool("preview", false, "Предпросмотр без подключения к PostgreSQL и без сохранения")
	address := flag.String("addr", ":8080", "Адрес HTTP сервера")
	flag.Parse()
	if *preview {
		log.Fatal(api.NewPreviewServer().Run(*address))
		return
	}

	dsn := os.Getenv("DATABASE_DSN")
	if dsn == "" {
		dsn = "host=127.0.0.1 user=postgres password=postgres dbname=container_loading port=5433 sslmode=disable"
	}

	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		log.Fatalf("Ошибка подключения к PostgreSQL: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("Ошибка получения соединения с PostgreSQL: %v", err)
	}
	defer sqlDB.Close()

	if err := sqlDB.Ping(); err != nil {
		log.Fatalf("PostgreSQL недоступен: %v", err)
	}

	repo, err := repository.NewRepository(db)
	if err != nil {
		log.Fatalf("Ошибка инициализации репозитория: %v", err)
	}

	server, err := api.NewServer(repo)
	if err != nil {
		log.Fatal(err)
	}

	log.Printf("containership: http://localhost%s/containerships/feed", *address)
	if err := server.Run(*address); err != nil {
		log.Fatal(err)
	}
}
