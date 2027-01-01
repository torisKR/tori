// Original tiny compile/link/load fixture. No terminal, database, IO or provider.
#include <node_version.h>
#include <node_api.h>

static_assert(NODE_MODULE_VERSION == 137, "exact Node module ABI headers required");
static_assert(NAPI_VERSION == 10, "exact N-API fixture version required");

static napi_value round_trip(napi_env env, napi_callback_info info) {
    size_t argc = 1;
    napi_value argument;
    int32_t value = 0;
    napi_value result;
    if (napi_get_cb_info(env, info, &argc, &argument, nullptr, nullptr) != napi_ok ||
        argc != 1 || napi_get_value_int32(env, argument, &value) != napi_ok ||
        value < -1000 || value > 1000 ||
        napi_create_int32(env, value + 17, &result) != napi_ok) {
        napi_throw_type_error(env, nullptr, "invalid synthetic fixture input");
        return nullptr;
    }
    return result;
}

NAPI_MODULE_INIT() {
    napi_value function, module_abi, napi_version;
    if (napi_create_function(env, "roundTrip", NAPI_AUTO_LENGTH, round_trip, nullptr, &function) != napi_ok ||
        napi_create_int32(env, NODE_MODULE_VERSION, &module_abi) != napi_ok ||
        napi_create_int32(env, NAPI_VERSION, &napi_version) != napi_ok ||
        napi_set_named_property(env, exports, "roundTrip", function) != napi_ok ||
        napi_set_named_property(env, exports, "moduleABI", module_abi) != napi_ok ||
        napi_set_named_property(env, exports, "napiVersion", napi_version) != napi_ok) {
        napi_throw_error(env, nullptr, "synthetic fixture initialization failed");
        return nullptr;
    }
    return exports;
}
