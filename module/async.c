#include <php.h>
#include <Zend/zend_exceptions.h>
#include <Zend/zend_smart_str.h>
#include <ext/json/php_json.h>
#include <ext/spl/spl_exceptions.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

#include "_cgo_export.h"
#include "async.h"
#include "async_arginfo.h"

ZEND_BEGIN_MODULE_GLOBALS(async)
	HashTable *active_handles;
ZEND_END_MODULE_GLOBALS(async)

ZEND_DECLARE_MODULE_GLOBALS(async)

#define ASYNC_G(v) ZEND_MODULE_GLOBALS_ACCESSOR(async, v)

static PHP_GINIT_FUNCTION(async)
{
	async_globals->active_handles = NULL;
}

static zend_class_entry *runtime_exception_ce(void)
{
	return spl_ce_RuntimeException;
}

static void throw_runtime_from_cstr(char *message)
{
	if (message == NULL) {
		zend_throw_exception(runtime_exception_ce(), "async error", 0);
		return;
	}

	zend_throw_exception(runtime_exception_ce(), message, 0);
	free(message);
}

PHP_MINIT_FUNCTION(async)
{
	return SUCCESS;
}

PHP_RINIT_FUNCTION(async)
{
	ALLOC_HASHTABLE(ASYNC_G(active_handles));
	zend_hash_init(ASYNC_G(active_handles), 8, NULL, NULL, 0);
	return SUCCESS;
}

PHP_RSHUTDOWN_FUNCTION(async)
{
	zend_ulong handle;

	if (ASYNC_G(active_handles) == NULL) {
		return SUCCESS;
	}

	ZEND_HASH_FOREACH_NUM_KEY(ASYNC_G(active_handles), handle) {
		go_async_cancel((uint64_t) handle);
	} ZEND_HASH_FOREACH_END();

	zend_hash_destroy(ASYNC_G(active_handles));
	FREE_HASHTABLE(ASYNC_G(active_handles));
	ASYNC_G(active_handles) = NULL;

	return SUCCESS;
}

static void track_handle(uint64_t handle)
{
	zval dummy;

	if (ASYNC_G(active_handles) == NULL) {
		return;
	}

	ZVAL_NULL(&dummy);
	zend_hash_index_update(ASYNC_G(active_handles), (zend_ulong) handle, &dummy);
}

static void untrack_handle(uint64_t handle)
{
	if (ASYNC_G(active_handles) == NULL) {
		return;
	}

	zend_hash_index_del(ASYNC_G(active_handles), (zend_ulong) handle);
}

zend_module_entry async_module_entry = {
	STANDARD_MODULE_HEADER,
	"async",
	ext_functions,
	PHP_MINIT(async),
	NULL,
	PHP_RINIT(async),
	PHP_RSHUTDOWN(async),
	NULL,
	"0.1.0",
	ZEND_MODULE_GLOBALS(async),
	PHP_GINIT(async),
	NULL,
	NULL,
	STANDARD_MODULE_PROPERTIES_EX
};

PHP_FUNCTION(async)
{
	char *class_name;
	size_t class_name_len;
	zval *args = NULL;
	zval empty_args;
	smart_str json = {0};
	char *err = NULL;

	ZEND_PARSE_PARAMETERS_START(1, 2)
		Z_PARAM_STRING(class_name, class_name_len)
		Z_PARAM_OPTIONAL
		Z_PARAM_ARRAY(args)
	ZEND_PARSE_PARAMETERS_END();

	if (args == NULL) {
		array_init(&empty_args);
		args = &empty_args;
	}

	if (php_json_encode(&json, args, PHP_JSON_UNESCAPED_SLASHES) == FAILURE) {
		if (args == &empty_args) {
			zval_ptr_dtor(&empty_args);
		}
		smart_str_free(&json);
		zend_throw_exception(runtime_exception_ce(), "failed to encode async job args as JSON", 0);
		RETURN_THROWS();
	}

	if (args == &empty_args) {
		zval_ptr_dtor(&empty_args);
	}

	if (EG(exception)) {
		smart_str_free(&json);
		RETURN_THROWS();
	}

	if (json.s == NULL) {
		zend_throw_exception(runtime_exception_ce(), "failed to encode async job args as JSON", 0);
		RETURN_THROWS();
	}

	smart_str_0(&json);

	uint64_t handle = go_async_dispatch(class_name, class_name_len, ZSTR_VAL(json.s), ZSTR_LEN(json.s), &err);
	smart_str_free(&json);

	if (err != NULL) {
		throw_runtime_from_cstr(err);
		RETURN_THROWS();
	}

	track_handle(handle);

	RETURN_LONG((zend_long) handle);
}

PHP_FUNCTION(await)
{
	zend_long handle;
	double timeout = 5.0;
	char *err = NULL;
	char *json = NULL;

	ZEND_PARSE_PARAMETERS_START(1, 2)
		Z_PARAM_LONG(handle)
		Z_PARAM_OPTIONAL
		Z_PARAM_DOUBLE(timeout)
	ZEND_PARSE_PARAMETERS_END();

	untrack_handle((uint64_t) handle);

	json = go_async_await((uint64_t) handle, timeout, &err);
	if (err != NULL) {
		if (json != NULL) {
			free(json);
		}
		throw_runtime_from_cstr(err);
		RETURN_THROWS();
	}

	if (json == NULL) {
		RETURN_NULL();
	}

	php_json_decode(return_value, json, (int) strlen(json), 1, PHP_JSON_PARSER_DEFAULT_DEPTH);
	free(json);

	if (EG(exception)) {
		RETURN_THROWS();
	}
}

PHP_FUNCTION(async_workers)
{
	ZEND_PARSE_PARAMETERS_NONE();

	RETURN_LONG((zend_long) go_async_workers());
}
