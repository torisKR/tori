// Separate V8 module registration exercises the exact Node ABI137 linker.
#include <node.h>

static_assert(NODE_MODULE_VERSION == 137, "exact Node module ABI headers required");

static void round_trip(const v8::FunctionCallbackInfo<v8::Value>& info) {
    v8::Isolate* isolate = info.GetIsolate();
    if (info.Length() != 1 || !info[0]->IsInt32()) {
        isolate->ThrowException(v8::Exception::TypeError(
            v8::String::NewFromUtf8Literal(isolate, "invalid synthetic fixture input")));
        return;
    }
    int32_t value = info[0].As<v8::Int32>()->Value();
    if (value < -1000 || value > 1000) {
        isolate->ThrowException(v8::Exception::RangeError(
            v8::String::NewFromUtf8Literal(isolate, "invalid synthetic fixture range")));
        return;
    }
    info.GetReturnValue().Set(v8::Integer::New(isolate, value + 17));
}

NODE_MODULE_INIT() {
    v8::Isolate* isolate = context->GetIsolate();
    NODE_SET_METHOD(exports, "roundTrip", round_trip);
    exports->Set(context, v8::String::NewFromUtf8Literal(isolate, "moduleABI"),
        v8::Integer::New(isolate, NODE_MODULE_VERSION)).Check();
}
