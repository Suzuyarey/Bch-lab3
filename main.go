package main

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ==================== РЕЄСТР ====================

// RegistryRecord — запис реєстру дипломів/сертифікатів
type RegistryRecord struct {
	RecordID    string `json:"record_id"`   // унікальний ідентифікатор
	FullName    string `json:"full_name"`   // ПІБ
	Degree      string `json:"degree"`      // ступінь (бакалавр, магістр тощо)
	Institution string `json:"institution"` // навчальний заклад
	Data        string `json:"data"`        // додаткові дані (спеціальність, серійний номер тощо)
	Timestamp   int64  `json:"timestamp"`   // час створення запису
}

// ==================== БЛОКЧЕЙН ====================

// Transaction — транзакція, що переносить запис реєстру
type Transaction struct {
	Type   string         `json:"type"`   // тип транзакції ("registry")
	Record RegistryRecord `json:"record"` // дані запису реєстру
}

// Block — блок блокчейну
type Block struct {
	Index        int           `json:"index"`
	Timestamp    int64         `json:"timestamp"`
	Transactions []Transaction `json:"transactions"`
	Proof        int           `json:"proof"`
	PreviousHash string        `json:"previous_hash"`
	Hash         string        `json:"hash"`
}

// Blockchain — структура блокчейну з Mempool
type Blockchain struct {
	Chain   []Block       `json:"chain"`
	Mempool []Transaction `json:"mempool"`
}

// NewBlockchain — ініціалізація з genesis-блоком
func NewBlockchain() *Blockchain {
	bc := &Blockchain{}
	genesis := Block{
		Index:        1,
		Timestamp:    time.Now().Unix(),
		Transactions: []Transaction{},
		Proof:        100,
		PreviousHash: "0",
	}
	genesis.Hash = hashBlock(genesis)
	bc.Chain = append(bc.Chain, genesis)
	return bc
}

// hashBlock — обчислює SHA-256 хеш блоку
func hashBlock(block Block) string {
	record := fmt.Sprintf("%d%d%v%d%s",
		block.Index,
		block.Timestamp,
		block.Transactions,
		block.Proof,
		block.PreviousHash,
	)
	h := sha256.New()
	h.Write([]byte(record))
	return fmt.Sprintf("%x", h.Sum(nil))
}

// LastBlock — повертає останній блок
func (bc *Blockchain) LastBlock() Block {
	return bc.Chain[len(bc.Chain)-1]
}

// ValidProof — перевіряє умову складності (хеш починається з "0000")
func (bc *Blockchain) ValidProof(lastProof, proof int) bool {
	guess := fmt.Sprintf("%d%d", lastProof, proof)
	h := sha256.New()
	h.Write([]byte(guess))
	return fmt.Sprintf("%x", h.Sum(nil))[:4] == "0000"
}

// ProofOfWork — brute force пошук nonce
func (bc *Blockchain) ProofOfWork(lastProof int) int {
	proof := 0
	for !bc.ValidProof(lastProof, proof) {
		proof++
	}
	return proof
}

// NewBlock — створює новий блок з транзакціями з Mempool
func (bc *Blockchain) NewBlock(proof int, previousHash string) Block {
	block := Block{
		Index:        len(bc.Chain) + 1,
		Timestamp:    time.Now().Unix(),
		Transactions: bc.Mempool,
		Proof:        proof,
		PreviousHash: previousHash,
	}
	block.Hash = hashBlock(block)
	bc.Mempool = []Transaction{}
	bc.Chain = append(bc.Chain, block)
	return block
}

// AddRecord — додає запис реєстру до Mempool у вигляді транзакції
func (bc *Blockchain) AddRecord(rec RegistryRecord) {
	tx := Transaction{
		Type:   "registry",
		Record: rec,
	}
	bc.Mempool = append(bc.Mempool, tx)
}

// GetAllRecords — обходить весь блокчейн і збирає всі записи реєстру
func (bc *Blockchain) GetAllRecords() []RegistryRecord {
	var records []RegistryRecord
	for _, block := range bc.Chain {
		for _, tx := range block.Transactions {
			if tx.Type == "registry" {
				records = append(records, tx.Record)
			}
		}
	}
	return records
}

// FindRecord — шукає запис за RecordID у всьому блокчейні
func (bc *Blockchain) FindRecord(id string) (*RegistryRecord, int) {
	for _, block := range bc.Chain {
		for _, tx := range block.Transactions {
			if tx.Type == "registry" && tx.Record.RecordID == id {
				return &tx.Record, block.Index
			}
		}
	}
	return nil, -1
}

// ==================== ВІДПОВІДІ API ====================

func successResponse(data interface{}) gin.H {
	return gin.H{"status": "success", "data": data}
}

func errorResponse(msg string) gin.H {
	return gin.H{"status": "error", "message": msg}
}

// ==================== ОБРОБНИКИ ====================

// POST /registry/record — додати запис реєстру до Mempool
func addRecord(bc *Blockchain) gin.HandlerFunc {
	return func(c *gin.Context) {
		var input struct {
			FullName    string `json:"full_name"`
			Degree      string `json:"degree"`
			Institution string `json:"institution"`
			Data        string `json:"data"`
		}
		if err := c.ShouldBindJSON(&input); err != nil {
			c.JSON(http.StatusBadRequest, errorResponse("Невірний формат даних: "+err.Error()))
			return
		}
		if input.FullName == "" || input.Degree == "" || input.Institution == "" {
			c.JSON(http.StatusBadRequest, errorResponse("Поля full_name, degree, institution є обов'язковими"))
			return
		}

		rec := RegistryRecord{
			RecordID:    uuid.New().String(),
			FullName:    input.FullName,
			Degree:      input.Degree,
			Institution: input.Institution,
			Data:        input.Data,
			Timestamp:   time.Now().Unix(),
		}
		bc.AddRecord(rec)

		c.JSON(http.StatusCreated, successResponse(gin.H{
			"message":     "Запис додано до Mempool. Виконайте GET /mine для підтвердження.",
			"record":      rec,
			"mempool_size": len(bc.Mempool),
		}))
	}
}

// GET /registry/records — отримати всі записи реєстру з блокчейну
func getRecords(bc *Blockchain) gin.HandlerFunc {
	return func(c *gin.Context) {
		records := bc.GetAllRecords()
		if records == nil {
			records = []RegistryRecord{}
		}
		c.JSON(http.StatusOK, successResponse(gin.H{
			"records": records,
			"total":   len(records),
		}))
	}
}

// GET /registry/verify/:id — перевірка існування запису за RecordID
func verifyRecord(bc *Blockchain) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := c.Param("id")
		rec, blockIndex := bc.FindRecord(id)
		if rec == nil {
			c.JSON(http.StatusNotFound, gin.H{
				"status":   "not_found",
				"verified": false,
				"message":  fmt.Sprintf("Запис з ID '%s' не знайдено в блокчейні", id),
			})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"status":      "verified",
			"verified":    true,
			"record":      rec,
			"block_index": blockIndex,
			"message":     fmt.Sprintf("Запис підтверджено — знаходиться в блоці #%d", blockIndex),
		})
	}
}

// GET /mine — майнінг нового блоку
func mine(bc *Blockchain) gin.HandlerFunc {
	return func(c *gin.Context) {
		if len(bc.Mempool) == 0 {
			c.JSON(http.StatusOK, gin.H{
				"status":  "skipped",
				"message": "Mempool порожній — нема що майнити",
			})
			return
		}
		lastBlock := bc.LastBlock()
		proof := bc.ProofOfWork(lastBlock.Proof)
		newBlock := bc.NewBlock(proof, lastBlock.Hash)

		c.JSON(http.StatusOK, successResponse(gin.H{
			"message": "Новий блок успішно створено!",
			"block":   newBlock,
		}))
	}
}

// GET /blockchain — весь ланцюг блоків
func getBlockchain(bc *Blockchain) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, successResponse(gin.H{
			"chain":  bc.Chain,
			"length": len(bc.Chain),
		}))
	}
}

// GET /mempool — поточний Mempool
func getMempool(bc *Blockchain) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.JSON(http.StatusOK, successResponse(gin.H{
			"mempool": bc.Mempool,
			"count":   len(bc.Mempool),
		}))
	}
}

// ==================== MAIN ====================

func main() {
	bc := NewBlockchain()
	r := gin.Default()

	// Ендпоінти реєстру дипломів
	r.POST("/registry/record", addRecord(bc))
	r.GET("/registry/records", getRecords(bc))
	r.GET("/registry/verify/:id", verifyRecord(bc))

	// Ендпоінти блокчейну
	r.GET("/mine", mine(bc))
	r.GET("/blockchain", getBlockchain(bc))
	r.GET("/mempool", getMempool(bc))

	fmt.Println("=== Реєстр дипломів на блокчейні ===")
	fmt.Println("Сервер запущено на порту 8088")
	fmt.Println()
	fmt.Println("Ендпоінти реєстру:")
	fmt.Println("  POST http://localhost:8088/registry/record      — додати диплом")
	fmt.Println("  GET  http://localhost:8088/registry/records     — всі дипломи")
	fmt.Println("  GET  http://localhost:8088/registry/verify/:id  — перевірити диплом за ID")
	fmt.Println()
	fmt.Println("Ендпоінти блокчейну:")
	fmt.Println("  GET  http://localhost:8088/mine        — майнінг")
	fmt.Println("  GET  http://localhost:8088/blockchain  — весь ланцюг")
	fmt.Println("  GET  http://localhost:8088/mempool     — mempool")

	r.Run(":8088")
}
