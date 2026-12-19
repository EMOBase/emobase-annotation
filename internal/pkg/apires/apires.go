// Package apires writes error responses. Success responses are written by the
// handlers themselves as the bare JSON the replaced Java services returned.
package apires

import (
	"github.com/gin-contrib/requestid"
	"github.com/gin-gonic/gin"
)

func Fail(c *gin.Context, status int, message string) {
	c.JSON(status, gin.H{"error": message, "requestId": requestid.Get(c)})
}

func AbortFail(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": message, "requestId": requestid.Get(c)})
}
