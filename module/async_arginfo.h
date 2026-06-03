/* This is a generated-compatible file, edit async.stub.php and regenerate when tooling is available. */

ZEND_BEGIN_ARG_WITH_RETURN_TYPE_INFO_EX(arginfo_async, 0, 1, IS_LONG, 0)
	ZEND_ARG_TYPE_INFO(0, class, IS_STRING, 0)
	ZEND_ARG_TYPE_INFO_WITH_DEFAULT_VALUE(0, args, IS_ARRAY, 0, "[]")
ZEND_END_ARG_INFO()

ZEND_BEGIN_ARG_WITH_RETURN_TYPE_INFO_EX(arginfo_await, 0, 1, IS_MIXED, 0)
	ZEND_ARG_TYPE_INFO(0, task, IS_LONG, 0)
	ZEND_ARG_TYPE_INFO_WITH_DEFAULT_VALUE(0, timeout, IS_DOUBLE, 0, "5.0")
ZEND_END_ARG_INFO()

ZEND_BEGIN_ARG_WITH_RETURN_TYPE_INFO_EX(arginfo_async_workers, 0, 0, IS_LONG, 0)
ZEND_END_ARG_INFO()

ZEND_FUNCTION(async);
ZEND_FUNCTION(await);
ZEND_FUNCTION(async_workers);

static const zend_function_entry ext_functions[] = {
	ZEND_FE(async, arginfo_async)
	ZEND_FE(await, arginfo_await)
	ZEND_FE(async_workers, arginfo_async_workers)
	ZEND_FE_END
};
