package database

import (
	"errors"
	"fmt"
	"log"

	"github.com/ice777x/haberlendir/pkg"
	_ "github.com/lib/pq"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type HaberlendirDB struct {
	db *gorm.DB
}

const (
	host     = "localhost"
	port     = 5432
	user     = "ice777x"
	password = "ice777x1"
	dbname   = "haberlendir"
)

func NewConnection() HaberlendirDB {
	dsName := fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=disable", host, port, user, password, dbname)
	db, err := gorm.Open(postgres.Open(dsName), &gorm.Config{})
	if err != nil {
		log.Fatal("Failed to connect database")
	}

	db.AutoMigrate(&pkg.News{}, &pkg.Node{})

	return HaberlendirDB{
		db: db,
	}
}

func (hdb *HaberlendirDB) FindOne(id int) ([]pkg.News, error) {
	var news []pkg.News
	tx := hdb.db.Find(&news, id)
	if tx.Error != nil {
		return nil, tx.Error
	}
	return news, nil
}

func (hdb *HaberlendirDB) Find(query string, limit int, skip int) ([]pkg.News, error) {
	var tx *gorm.DB
	var news []pkg.News
	if query != "" {
		query = "%" + query + "%"
		tx = hdb.db.Preload("Nodes").Limit(limit).Offset(skip).Find(&news, "title ILIKE ?", query)
	} else {
		tx = hdb.db.Preload("Nodes").Limit(limit).Offset(skip).Find(&news)
	}
	if tx.Error != nil {
		log.Println("Find: ", tx.Error)
		return nil, tx.Error
	}
	return news, nil
}

func (hdb *HaberlendirDB) ExistingURLs(urls []string) (map[string]struct{}, error) {
	existing := make(map[string]struct{})
	if len(urls) == 0 {
		return existing, nil
	}

	type urlRow struct {
		URL string
	}
	var rows []urlRow
	tx := hdb.db.Model(&pkg.News{}).Select("url").Where("url IN ?", urls).Find(&rows)
	if tx.Error != nil {
		return nil, tx.Error
	}
	for _, row := range rows {
		existing[row.URL] = struct{}{}
	}
	return existing, nil
}

func (hdb *HaberlendirDB) InsertOne(n pkg.News) (int64, error) {
	tx := hdb.db.Model(&pkg.News{}).Create(n)
	if tx.Error != nil {
		if errors.Is(tx.Error, gorm.ErrDuplicatedKey) { // Benzersiz kısıtlama hatasını kontrol et
			return -1, fmt.Errorf("duplicate news entry: %v", tx.Error)
		}
		return -1, tx.Error
	}
	return tx.RowsAffected, nil

}

func (hdb *HaberlendirDB) InsertMany(news []pkg.News) (int64, error) {
	if len(news) == 0 {
		return 0, nil
	}

	tx := hdb.db.Begin()
	if tx.Error != nil {
		return -1, tx.Error
	}

	createTx := tx.Omit("Nodes").Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "url"}}, DoNothing: true}).Create(&news)
	if createTx.Error != nil {
		tx.Rollback()
		fmt.Printf("tx.Error: %v\n", createTx.Error)
		return -1, createTx.Error
	}

	urls := make([]string, 0, len(news))
	for _, item := range news {
		if item.URL != "" {
			urls = append(urls, item.URL)
		}
	}

	type newsRow struct {
		ID  uint
		URL string
	}
	var rows []newsRow
	lookupTx := tx.Model(&pkg.News{}).Select("id", "url").Where("url IN ?", urls).Find(&rows)
	if lookupTx.Error != nil {
		tx.Rollback()
		return -1, lookupTx.Error
	}

	idByURL := make(map[string]uint, len(rows))
	for _, row := range rows {
		idByURL[row.URL] = row.ID
	}

	nodes := make([]pkg.Node, 0)
	for _, item := range news {
		newsID, ok := idByURL[item.URL]
		if !ok {
			continue
		}
		for _, node := range item.Nodes {
			node.NewsID = newsID
			nodes = append(nodes, node)
		}
	}

	if len(nodes) > 0 {
		nodesTx := tx.Create(&nodes)
		if nodesTx.Error != nil {
			tx.Rollback()
			return -1, nodesTx.Error
		}
	}

	if err := tx.Commit().Error; err != nil {
		return -1, err
	}

	return createTx.RowsAffected, nil
}

func (hdb *HaberlendirDB) DeleteOne(id int64) (int64, error) {
	tx := hdb.db.Delete(&pkg.News{}, id)
	if tx.Error != nil {
		return -1, tx.Error
	}
	return tx.RowsAffected, nil
}

func (hdb *HaberlendirDB) DeleteMany(ids []int64) (int64, error) {
	tx := hdb.db.Delete(&pkg.News{}, ids)
	if tx.Error != nil {
		return -1, tx.Error
	}
	return tx.RowsAffected, nil
}
