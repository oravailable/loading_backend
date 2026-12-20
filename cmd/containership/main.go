package main

import (
	"log"
	"os"

	"containerships/internal/api"
	"containerships/internal/app/repository"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func main() {
	dsn := os.Getenv("DATABASE_DSN")
	if dsn == "" {
		dsn = "host=127.0.0.1 user=postgres password=postgres dbname=containership_stage2 port=5433 sslmode=disable"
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

	server := api.NewServer(repo)
	log.Print("http://127.0.0.1:8084/containerships/feed")
	log.Fatal(server.Run("127.0.0.1:8084"))
}
