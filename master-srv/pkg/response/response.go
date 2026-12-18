package response

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// APIResponse defines the standard JSON envelope for all puskesmas-api endpoints.
type APIResponse struct {
	Success bool        `json:"success"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
	Meta    interface{} `json:"meta,omitempty"`
	Errors  interface{} `json:"errors,omitempty"`
}

// PaginationMeta holds pagination metadata for list responses.
type PaginationMeta struct {
	Page  int   `json:"page"`
	Limit int   `json:"limit"`
	Total int64 `json:"total"`
}

// JSONSuccess writes a successful JSON response with the given HTTP status code.
func JSONSuccess(c *gin.Context, status int, message string, data interface{}, meta interface{}) {
	c.JSON(status, APIResponse{
		Success: true,
		Message: message,
		Data:    data,
		Meta:    meta,
	})
}

// JSONError writes an error JSON response with the given HTTP status code.
func JSONError(c *gin.Context, status int, message string, errs interface{}) {
	c.JSON(status, APIResponse{
		Success: false,
		Message: message,
		Errors:  errs,
	})
}

// OK writes a 200 OK JSON response.
func OK(c *gin.Context, message string, data interface{}, meta interface{}) {
	JSONSuccess(c, http.StatusOK, message, data, meta)
}

// Created writes a 201 Created JSON response.
func Created(c *gin.Context, message string, data interface{}) {
	JSONSuccess(c, http.StatusCreated, message, data, nil)
}

// BadRequest writes a 400 Bad Request JSON response.
func BadRequest(c *gin.Context, message string, errs interface{}) {
	JSONError(c, http.StatusBadRequest, message, errs)
}

// NotFound writes a 404 Not Found JSON response.
func NotFound(c *gin.Context, message string) {
	JSONError(c, http.StatusNotFound, message, nil)
}

// Conflict writes a 409 Conflict JSON response.
func Conflict(c *gin.Context, message string, errs interface{}) {
	JSONError(c, http.StatusConflict, message, errs)
}

// InternalError writes a generic 500 Internal Server Error JSON response without leaking internal details.
func InternalError(c *gin.Context, message string) {
	JSONError(c, http.StatusInternalServerError, message, nil)
}
