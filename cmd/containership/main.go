package main

import (
	"flag"
	"log"
	"net"
	"os"

	"containerships/internal/api"
	"containerships/internal/app/repository"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	preview := flag.Bool("preview", false, "Предпросмотр без подключения к PostgreSQL и без сохранения")
	address := flag.String("addr", "127.0.0.1:8083", "Адрес HTTP сервера")
	flag.Parse()
	host, _, err := net.SplitHostPort(*address)
	if err != nil || host != "127.0.0.1" {
		log.Fatal("Режим с фиксированным создателем доступен только на 127.0.0.1")
	}
	if *preview {
		log.Fatal(api.NewPreviewServer().Run(*address))
		return
	}

	dsn := os.Getenv("DATABASE_DSN")
	if dsn == "" {
		log.Fatal("Укажите DATABASE_DSN для отдельной демонстрационной БД")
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

	log.Printf("containership: http://%s/containerships/feed", *address)
	if err := server.Run(*address); err != nil {
		log.Fatal(err)
	}
}
