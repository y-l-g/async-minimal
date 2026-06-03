package async

/*
#include <stdlib.h>
#include "async.h"
*/
import "C"
import (
	"unsafe"

	"github.com/dunglas/frankenphp"
)

func init() {
	frankenphp.RegisterExtension(unsafe.Pointer(&C.async_module_entry))
}
