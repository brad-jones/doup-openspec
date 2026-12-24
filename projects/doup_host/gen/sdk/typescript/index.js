// @bun
var __create = Object.create;
var __getProtoOf = Object.getPrototypeOf;
var __defProp = Object.defineProperty;
var __getOwnPropNames = Object.getOwnPropertyNames;
var __hasOwnProp = Object.prototype.hasOwnProperty;
function __accessProp(key) {
  return this[key];
}
var __toESMCache_node;
var __toESMCache_esm;
var __toESM = (mod, isNodeMode, target) => {
  var canCache = mod != null && typeof mod === "object";
  if (canCache) {
    var cache = isNodeMode ? __toESMCache_node ??= new WeakMap : __toESMCache_esm ??= new WeakMap;
    var cached = cache.get(mod);
    if (cached)
      return cached;
  }
  target = mod != null ? __create(__getProtoOf(mod)) : {};
  const to = isNodeMode || !mod || !mod.__esModule || !__hasOwnProp.call(mod, "default") ? __defProp(target, "default", { value: mod, enumerable: true }) : target;
  if (mod && typeof mod === "object" || typeof mod === "function") {
    for (let key of __getOwnPropNames(mod))
      if (!__hasOwnProp.call(to, key))
        __defProp(to, key, {
          get: __accessProp.bind(mod, key),
          enumerable: true
        });
  }
  if (canCache)
    cache.set(mod, to);
  return to;
};
var __commonJS = (cb, mod) => () => (mod || cb((mod = { exports: {} }).exports, mod), mod.exports);
var __returnValue = (v) => v;
function __exportSetter(name, newValue) {
  this[name] = __returnValue.bind(null, newValue);
}
var __export = (target, all) => {
  for (var name in all)
    __defProp(target, name, {
      get: all[name],
      enumerable: true,
      configurable: true,
      set: __exportSetter.bind(all, name)
    });
};
var __require = import.meta.require;

// node_modules/.bun/vscode-jsonrpc@10.0.2/node_modules/vscode-jsonrpc/lib/common/is.js
var require_is = __commonJS(function(exports) {
  Object.defineProperty(exports, "__esModule", { value: true });
  exports.boolean = boolean;
  exports.string = string;
  exports.number = number;
  exports.error = error;
  exports.func = func;
  exports.array = array;
  exports.stringArray = stringArray;
  function boolean(value) {
    return value === true || value === false;
  }
  function string(value) {
    return typeof value === "string" || value instanceof String;
  }
  function number(value) {
    return typeof value === "number" || value instanceof Number;
  }
  function error(value) {
    return value instanceof Error;
  }
  function func(value) {
    return typeof value === "function";
  }
  function array(value) {
    return Array.isArray(value);
  }
  function stringArray(value) {
    return array(value) && value.every((elem) => string(elem));
  }
});

// node_modules/.bun/vscode-jsonrpc@10.0.2/node_modules/vscode-jsonrpc/lib/common/messages.js
var require_messages = __commonJS(function(exports) {
  var __createBinding = exports && exports.__createBinding || (Object.create ? function(o, m, k, k2) {
    if (k2 === undefined)
      k2 = k;
    var desc = Object.getOwnPropertyDescriptor(m, k);
    if (!desc || ("get" in desc ? !m.__esModule : desc.writable || desc.configurable)) {
      desc = { enumerable: true, get: function() {
        return m[k];
      } };
    }
    Object.defineProperty(o, k2, desc);
  } : function(o, m, k, k2) {
    if (k2 === undefined)
      k2 = k;
    o[k2] = m[k];
  });
  var __setModuleDefault = exports && exports.__setModuleDefault || (Object.create ? function(o, v) {
    Object.defineProperty(o, "default", { enumerable: true, value: v });
  } : function(o, v) {
    o["default"] = v;
  });
  var __importStar = exports && exports.__importStar || function() {
    var ownKeys = function(o) {
      ownKeys = Object.getOwnPropertyNames || function(o) {
        var ar = [];
        for (var k in o)
          if (Object.prototype.hasOwnProperty.call(o, k))
            ar[ar.length] = k;
        return ar;
      };
      return ownKeys(o);
    };
    return function(mod) {
      if (mod && mod.__esModule)
        return mod;
      var result = {};
      if (mod != null) {
        for (var k = ownKeys(mod), i = 0;i < k.length; i++)
          if (k[i] !== "default")
            __createBinding(result, mod, k[i]);
      }
      __setModuleDefault(result, mod);
      return result;
    };
  }();
  Object.defineProperty(exports, "__esModule", { value: true });
  exports.Message = exports.NotificationType9 = exports.NotificationType8 = exports.NotificationType7 = exports.NotificationType6 = exports.NotificationType5 = exports.NotificationType4 = exports.NotificationType3 = exports.NotificationType2 = exports.NotificationType1 = exports.NotificationType0 = exports.NotificationType = exports.RequestType9 = exports.RequestType8 = exports.RequestType7 = exports.RequestType6 = exports.RequestType5 = exports.RequestType4 = exports.RequestType3 = exports.RequestType2 = exports.RequestType1 = exports.RequestType = exports.RequestType0 = exports.AbstractMessageSignature = exports.ParameterStructures = exports.ResponseError = exports.ErrorCodes = undefined;
  var is = __importStar(require_is());
  var ErrorCodes;
  (function(ErrorCodes) {
    ErrorCodes.ParseError = -32700;
    ErrorCodes.InvalidRequest = -32600;
    ErrorCodes.MethodNotFound = -32601;
    ErrorCodes.InvalidParams = -32602;
    ErrorCodes.InternalError = -32603;
    ErrorCodes.jsonrpcReservedErrorRangeStart = -32099;
    ErrorCodes.serverErrorStart = -32099;
    ErrorCodes.MessageWriteError = -32099;
    ErrorCodes.MessageReadError = -32098;
    ErrorCodes.PendingResponseRejected = -32097;
    ErrorCodes.ConnectionInactive = -32096;
    ErrorCodes.ServerNotInitialized = -32002;
    ErrorCodes.UnknownErrorCode = -32001;
    ErrorCodes.jsonrpcReservedErrorRangeEnd = -32000;
    ErrorCodes.serverErrorEnd = -32000;
  })(ErrorCodes || (exports.ErrorCodes = ErrorCodes = {}));

  class ResponseError extends Error {
    code;
    data;
    constructor(code, message, data) {
      super(message);
      this.code = is.number(code) ? code : ErrorCodes.UnknownErrorCode;
      this.data = data;
      Object.setPrototypeOf(this, ResponseError.prototype);
    }
    toJson() {
      const result = {
        code: this.code,
        message: this.message
      };
      if (this.data !== undefined) {
        result.data = this.data;
      }
      return result;
    }
  }
  exports.ResponseError = ResponseError;

  class ParameterStructures {
    kind;
    static auto = new ParameterStructures("auto");
    static byPosition = new ParameterStructures("byPosition");
    static byName = new ParameterStructures("byName");
    constructor(kind) {
      this.kind = kind;
    }
    static is(value) {
      return value === ParameterStructures.auto || value === ParameterStructures.byName || value === ParameterStructures.byPosition;
    }
    toString() {
      return this.kind;
    }
  }
  exports.ParameterStructures = ParameterStructures;

  class AbstractMessageSignature {
    method;
    numberOfParams;
    constructor(method, numberOfParams) {
      this.method = method;
      this.numberOfParams = numberOfParams;
    }
    get parameterStructures() {
      return ParameterStructures.auto;
    }
  }
  exports.AbstractMessageSignature = AbstractMessageSignature;

  class RequestType0 extends AbstractMessageSignature {
    _;
    constructor(method) {
      super(method, 0);
    }
  }
  exports.RequestType0 = RequestType0;

  class RequestType extends AbstractMessageSignature {
    _parameterStructures;
    _;
    constructor(method, _parameterStructures = ParameterStructures.auto) {
      super(method, 1);
      this._parameterStructures = _parameterStructures;
    }
    get parameterStructures() {
      return this._parameterStructures;
    }
  }
  exports.RequestType = RequestType;

  class RequestType1 extends AbstractMessageSignature {
    _parameterStructures;
    _;
    constructor(method, _parameterStructures = ParameterStructures.auto) {
      super(method, 1);
      this._parameterStructures = _parameterStructures;
    }
    get parameterStructures() {
      return this._parameterStructures;
    }
  }
  exports.RequestType1 = RequestType1;

  class RequestType2 extends AbstractMessageSignature {
    _;
    constructor(method) {
      super(method, 2);
    }
  }
  exports.RequestType2 = RequestType2;

  class RequestType3 extends AbstractMessageSignature {
    _;
    constructor(method) {
      super(method, 3);
    }
  }
  exports.RequestType3 = RequestType3;

  class RequestType4 extends AbstractMessageSignature {
    _;
    constructor(method) {
      super(method, 4);
    }
  }
  exports.RequestType4 = RequestType4;

  class RequestType5 extends AbstractMessageSignature {
    _;
    constructor(method) {
      super(method, 5);
    }
  }
  exports.RequestType5 = RequestType5;

  class RequestType6 extends AbstractMessageSignature {
    _;
    constructor(method) {
      super(method, 6);
    }
  }
  exports.RequestType6 = RequestType6;

  class RequestType7 extends AbstractMessageSignature {
    _;
    constructor(method) {
      super(method, 7);
    }
  }
  exports.RequestType7 = RequestType7;

  class RequestType8 extends AbstractMessageSignature {
    _;
    constructor(method) {
      super(method, 8);
    }
  }
  exports.RequestType8 = RequestType8;

  class RequestType9 extends AbstractMessageSignature {
    _;
    constructor(method) {
      super(method, 9);
    }
  }
  exports.RequestType9 = RequestType9;

  class NotificationType extends AbstractMessageSignature {
    _parameterStructures;
    _;
    constructor(method, _parameterStructures = ParameterStructures.auto) {
      super(method, 1);
      this._parameterStructures = _parameterStructures;
    }
    get parameterStructures() {
      return this._parameterStructures;
    }
  }
  exports.NotificationType = NotificationType;

  class NotificationType0 extends AbstractMessageSignature {
    _;
    constructor(method) {
      super(method, 0);
    }
  }
  exports.NotificationType0 = NotificationType0;

  class NotificationType1 extends AbstractMessageSignature {
    _parameterStructures;
    _;
    constructor(method, _parameterStructures = ParameterStructures.auto) {
      super(method, 1);
      this._parameterStructures = _parameterStructures;
    }
    get parameterStructures() {
      return this._parameterStructures;
    }
  }
  exports.NotificationType1 = NotificationType1;

  class NotificationType2 extends AbstractMessageSignature {
    _;
    constructor(method) {
      super(method, 2);
    }
  }
  exports.NotificationType2 = NotificationType2;

  class NotificationType3 extends AbstractMessageSignature {
    _;
    constructor(method) {
      super(method, 3);
    }
  }
  exports.NotificationType3 = NotificationType3;

  class NotificationType4 extends AbstractMessageSignature {
    _;
    constructor(method) {
      super(method, 4);
    }
  }
  exports.NotificationType4 = NotificationType4;

  class NotificationType5 extends AbstractMessageSignature {
    _;
    constructor(method) {
      super(method, 5);
    }
  }
  exports.NotificationType5 = NotificationType5;

  class NotificationType6 extends AbstractMessageSignature {
    _;
    constructor(method) {
      super(method, 6);
    }
  }
  exports.NotificationType6 = NotificationType6;

  class NotificationType7 extends AbstractMessageSignature {
    _;
    constructor(method) {
      super(method, 7);
    }
  }
  exports.NotificationType7 = NotificationType7;

  class NotificationType8 extends AbstractMessageSignature {
    _;
    constructor(method) {
      super(method, 8);
    }
  }
  exports.NotificationType8 = NotificationType8;

  class NotificationType9 extends AbstractMessageSignature {
    _;
    constructor(method) {
      super(method, 9);
    }
  }
  exports.NotificationType9 = NotificationType9;
  var Message;
  (function(Message) {
    function isRequest(message) {
      const candidate = message;
      return candidate && is.string(candidate.method) && (is.string(candidate.id) || is.number(candidate.id));
    }
    Message.isRequest = isRequest;
    function isNotification(message) {
      const candidate = message;
      return candidate && is.string(candidate.method) && message.id === undefined;
    }
    Message.isNotification = isNotification;
    function isResponse(message) {
      const candidate = message;
      return candidate && (candidate.result !== undefined || !!candidate.error) && (is.string(candidate.id) || is.number(candidate.id) || candidate.id === null);
    }
    Message.isResponse = isResponse;
  })(Message || (exports.Message = Message = {}));
});

// node_modules/.bun/vscode-jsonrpc@10.0.2/node_modules/vscode-jsonrpc/lib/common/linkedMap.js
var require_linkedMap = __commonJS(function(exports) {
  Object.defineProperty(exports, "__esModule", { value: true });
  exports.LRUCache = exports.LinkedMap = exports.Touch = undefined;
  var Touch;
  (function(Touch) {
    Touch.None = 0;
    Touch.First = 1;
    Touch.AsOld = Touch.First;
    Touch.Last = 2;
    Touch.AsNew = Touch.Last;
  })(Touch || (exports.Touch = Touch = {}));

  class LinkedMap {
    [Symbol.toStringTag] = "LinkedMap";
    _map;
    _head;
    _tail;
    _size;
    _state;
    constructor() {
      this._map = new Map;
      this._head = undefined;
      this._tail = undefined;
      this._size = 0;
      this._state = 0;
    }
    clear() {
      this._map.clear();
      this._head = undefined;
      this._tail = undefined;
      this._size = 0;
      this._state++;
    }
    isEmpty() {
      return !this._head && !this._tail;
    }
    get size() {
      return this._size;
    }
    get first() {
      return this._head?.value;
    }
    get last() {
      return this._tail?.value;
    }
    before(key) {
      const item = this._map.get(key);
      return item ? item.previous?.value : undefined;
    }
    after(key) {
      const item = this._map.get(key);
      return item ? item.next?.value : undefined;
    }
    has(key) {
      return this._map.has(key);
    }
    get(key, touch = Touch.None) {
      const item = this._map.get(key);
      if (!item) {
        return;
      }
      if (touch !== Touch.None) {
        this.touch(item, touch);
      }
      return item.value;
    }
    set(key, value, touch = Touch.None) {
      let item = this._map.get(key);
      if (item) {
        item.value = value;
        if (touch !== Touch.None) {
          this.touch(item, touch);
        }
      } else {
        item = { key, value, next: undefined, previous: undefined };
        switch (touch) {
          case Touch.None:
            this.addItemLast(item);
            break;
          case Touch.First:
            this.addItemFirst(item);
            break;
          case Touch.Last:
            this.addItemLast(item);
            break;
          default:
            this.addItemLast(item);
            break;
        }
        this._map.set(key, item);
        this._size++;
      }
      return this;
    }
    delete(key) {
      const existed = this._map.has(key);
      this.remove(key);
      return existed;
    }
    remove(key) {
      const item = this._map.get(key);
      if (!item) {
        return;
      }
      this._map.delete(key);
      this.removeItem(item);
      this._size--;
      return item.value;
    }
    shift() {
      if (!this._head && !this._tail) {
        return;
      }
      if (!this._head || !this._tail) {
        throw new Error("Invalid list");
      }
      const item = this._head;
      this._map.delete(item.key);
      this.removeItem(item);
      this._size--;
      return item.value;
    }
    forEach(callbackfn, thisArg) {
      const state = this._state;
      let current = this._head;
      while (current) {
        if (thisArg) {
          callbackfn.bind(thisArg)(current.value, current.key, this);
        } else {
          callbackfn(current.value, current.key, this);
        }
        if (this._state !== state) {
          throw new Error(`LinkedMap got modified during iteration.`);
        }
        current = current.next;
      }
    }
    keys() {
      const state = this._state;
      let current = this._head;
      const iterator = {
        [Symbol.iterator]: () => {
          return iterator;
        },
        next: () => {
          if (this._state !== state) {
            throw new Error(`LinkedMap got modified during iteration.`);
          }
          if (current) {
            const result = { value: current.key, done: false };
            current = current.next;
            return result;
          } else {
            return { value: undefined, done: true };
          }
        }
      };
      return iterator;
    }
    values() {
      const state = this._state;
      let current = this._head;
      const iterator = {
        [Symbol.iterator]: () => {
          return iterator;
        },
        next: () => {
          if (this._state !== state) {
            throw new Error(`LinkedMap got modified during iteration.`);
          }
          if (current) {
            const result = { value: current.value, done: false };
            current = current.next;
            return result;
          } else {
            return { value: undefined, done: true };
          }
        }
      };
      return iterator;
    }
    entries() {
      const state = this._state;
      let current = this._head;
      const iterator = {
        [Symbol.iterator]: () => {
          return iterator;
        },
        next: () => {
          if (this._state !== state) {
            throw new Error(`LinkedMap got modified during iteration.`);
          }
          if (current) {
            const result = { value: [current.key, current.value], done: false };
            current = current.next;
            return result;
          } else {
            return { value: undefined, done: true };
          }
        }
      };
      return iterator;
    }
    [Symbol.iterator]() {
      return this.entries();
    }
    trimOld(newSize) {
      if (newSize >= this.size) {
        return;
      }
      if (newSize === 0) {
        this.clear();
        return;
      }
      let current = this._head;
      let currentSize = this.size;
      while (current && currentSize > newSize) {
        this._map.delete(current.key);
        current = current.next;
        currentSize--;
      }
      this._head = current;
      this._size = currentSize;
      if (current) {
        current.previous = undefined;
      }
      this._state++;
    }
    addItemFirst(item) {
      if (!this._head && !this._tail) {
        this._tail = item;
      } else if (!this._head) {
        throw new Error("Invalid list");
      } else {
        item.next = this._head;
        this._head.previous = item;
      }
      this._head = item;
      this._state++;
    }
    addItemLast(item) {
      if (!this._head && !this._tail) {
        this._head = item;
      } else if (!this._tail) {
        throw new Error("Invalid list");
      } else {
        item.previous = this._tail;
        this._tail.next = item;
      }
      this._tail = item;
      this._state++;
    }
    removeItem(item) {
      if (item === this._head && item === this._tail) {
        this._head = undefined;
        this._tail = undefined;
      } else if (item === this._head) {
        if (!item.next) {
          throw new Error("Invalid list");
        }
        item.next.previous = undefined;
        this._head = item.next;
      } else if (item === this._tail) {
        if (!item.previous) {
          throw new Error("Invalid list");
        }
        item.previous.next = undefined;
        this._tail = item.previous;
      } else {
        const next = item.next;
        const previous = item.previous;
        if (!next || !previous) {
          throw new Error("Invalid list");
        }
        next.previous = previous;
        previous.next = next;
      }
      item.next = undefined;
      item.previous = undefined;
      this._state++;
    }
    touch(item, touch) {
      if (!this._head || !this._tail) {
        throw new Error("Invalid list");
      }
      if (touch !== Touch.First && touch !== Touch.Last) {
        return;
      }
      if (touch === Touch.First) {
        if (item === this._head) {
          return;
        }
        const next = item.next;
        const previous = item.previous;
        if (item === this._tail) {
          previous.next = undefined;
          this._tail = previous;
        } else {
          next.previous = previous;
          previous.next = next;
        }
        item.previous = undefined;
        item.next = this._head;
        this._head.previous = item;
        this._head = item;
        this._state++;
      } else if (touch === Touch.Last) {
        if (item === this._tail) {
          return;
        }
        const next = item.next;
        const previous = item.previous;
        if (item === this._head) {
          next.previous = undefined;
          this._head = next;
        } else {
          next.previous = previous;
          previous.next = next;
        }
        item.next = undefined;
        item.previous = this._tail;
        this._tail.next = item;
        this._tail = item;
        this._state++;
      }
    }
    toJSON() {
      const data = [];
      this.forEach((value, key) => {
        data.push([key, value]);
      });
      return data;
    }
    fromJSON(data) {
      this.clear();
      for (const [key, value] of data) {
        this.set(key, value);
      }
    }
  }
  exports.LinkedMap = LinkedMap;

  class LRUCache extends LinkedMap {
    _limit;
    _ratio;
    constructor(limit, ratio = 1) {
      super();
      this._limit = limit;
      this._ratio = Math.min(Math.max(0, ratio), 1);
    }
    get limit() {
      return this._limit;
    }
    set limit(limit) {
      this._limit = limit;
      this.checkTrim();
    }
    get ratio() {
      return this._ratio;
    }
    set ratio(ratio) {
      this._ratio = Math.min(Math.max(0, ratio), 1);
      this.checkTrim();
    }
    get(key, touch = Touch.AsNew) {
      return super.get(key, touch);
    }
    peek(key) {
      return super.get(key, Touch.None);
    }
    set(key, value) {
      super.set(key, value, Touch.Last);
      this.checkTrim();
      return this;
    }
    checkTrim() {
      if (this.size > this._limit) {
        this.trimOld(Math.round(this._limit * this._ratio));
      }
    }
  }
  exports.LRUCache = LRUCache;
});

// node_modules/.bun/vscode-jsonrpc@10.0.2/node_modules/vscode-jsonrpc/lib/common/disposable.js
var require_disposable = __commonJS(function(exports) {
  Object.defineProperty(exports, "__esModule", { value: true });
  exports.Disposable = undefined;
  var Disposable;
  (function(Disposable) {
    function create(func) {
      return {
        dispose: func
      };
    }
    Disposable.create = create;
  })(Disposable || (exports.Disposable = Disposable = {}));
});

// node_modules/.bun/vscode-jsonrpc@10.0.2/node_modules/vscode-jsonrpc/lib/common/ral.js
var require_ral = __commonJS(function(exports) {
  Object.defineProperty(exports, "__esModule", { value: true });
  var _ral;
  function RAL() {
    if (_ral === undefined) {
      throw new Error(`No runtime abstraction layer installed`);
    }
    return _ral;
  }
  (function(RAL) {
    function install(ral) {
      if (ral === undefined) {
        throw new Error(`No runtime abstraction layer provided`);
      }
      _ral = ral;
    }
    RAL.install = install;
  })(RAL || (RAL = {}));
  exports.default = RAL;
});

// node_modules/.bun/vscode-jsonrpc@10.0.2/node_modules/vscode-jsonrpc/lib/common/events.js
var require_events = __commonJS(function(exports) {
  var __importDefault = exports && exports.__importDefault || function(mod) {
    return mod && mod.__esModule ? mod : { default: mod };
  };
  Object.defineProperty(exports, "__esModule", { value: true });
  exports.Emitter = exports.Event = undefined;
  var ral_1 = __importDefault(require_ral());
  var Event;
  (function(Event) {
    const _disposable = { dispose() {} };
    Event.None = function() {
      return _disposable;
    };
  })(Event || (exports.Event = Event = {}));

  class CallbackList {
    _callbacks;
    _contexts;
    add(callback, context = null, bucket) {
      if (!this._callbacks) {
        this._callbacks = [];
        this._contexts = [];
      }
      this._callbacks.push(callback);
      this._contexts.push(context);
      if (Array.isArray(bucket)) {
        bucket.push({ dispose: () => this.remove(callback, context) });
      }
    }
    remove(callback, context = null) {
      if (!this._callbacks) {
        return;
      }
      let foundCallbackWithDifferentContext = false;
      for (let i = 0, len = this._callbacks.length;i < len; i++) {
        if (this._callbacks[i] === callback) {
          if (this._contexts[i] === context) {
            this._callbacks.splice(i, 1);
            this._contexts.splice(i, 1);
            return;
          } else {
            foundCallbackWithDifferentContext = true;
          }
        }
      }
      if (foundCallbackWithDifferentContext) {
        throw new Error("When adding a listener with a context, you should remove it with the same context");
      }
    }
    invoke(...args) {
      if (!this._callbacks) {
        return [];
      }
      const ret = [], callbacks = this._callbacks.slice(0), contexts = this._contexts.slice(0);
      for (let i = 0, len = callbacks.length;i < len; i++) {
        try {
          ret.push(callbacks[i].apply(contexts[i], args));
        } catch (e) {
          (0, ral_1.default)().console.error(e);
        }
      }
      return ret;
    }
    isEmpty() {
      return !this._callbacks || this._callbacks.length === 0;
    }
    dispose() {
      this._callbacks = undefined;
      this._contexts = undefined;
    }
  }

  class Emitter {
    _options;
    static _noop = function() {};
    _event;
    _callbacks;
    constructor(_options) {
      this._options = _options;
    }
    get event() {
      if (!this._event) {
        this._event = (listener, thisArgs, disposables) => {
          if (!this._callbacks) {
            this._callbacks = new CallbackList;
          }
          if (this._options && this._options.onFirstListenerAdd && this._callbacks.isEmpty()) {
            this._options.onFirstListenerAdd(this);
          }
          this._callbacks.add(listener, thisArgs);
          const result = {
            dispose: () => {
              if (!this._callbacks) {
                return;
              }
              this._callbacks.remove(listener, thisArgs);
              result.dispose = Emitter._noop;
              if (this._options && this._options.onLastListenerRemove && this._callbacks.isEmpty()) {
                this._options.onLastListenerRemove(this);
              }
            }
          };
          if (Array.isArray(disposables)) {
            disposables.push(result);
          }
          return result;
        };
      }
      return this._event;
    }
    fire(event) {
      if (this._callbacks) {
        this._callbacks.invoke.call(this._callbacks, event);
      }
    }
    dispose() {
      if (this._callbacks) {
        this._callbacks.dispose();
        this._callbacks = undefined;
      }
    }
  }
  exports.Emitter = Emitter;
});

// node_modules/.bun/vscode-jsonrpc@10.0.2/node_modules/vscode-jsonrpc/lib/common/cancellation.js
var require_cancellation = __commonJS(function(exports) {
  var __createBinding = exports && exports.__createBinding || (Object.create ? function(o, m, k, k2) {
    if (k2 === undefined)
      k2 = k;
    var desc = Object.getOwnPropertyDescriptor(m, k);
    if (!desc || ("get" in desc ? !m.__esModule : desc.writable || desc.configurable)) {
      desc = { enumerable: true, get: function() {
        return m[k];
      } };
    }
    Object.defineProperty(o, k2, desc);
  } : function(o, m, k, k2) {
    if (k2 === undefined)
      k2 = k;
    o[k2] = m[k];
  });
  var __setModuleDefault = exports && exports.__setModuleDefault || (Object.create ? function(o, v) {
    Object.defineProperty(o, "default", { enumerable: true, value: v });
  } : function(o, v) {
    o["default"] = v;
  });
  var __importStar = exports && exports.__importStar || function() {
    var ownKeys = function(o) {
      ownKeys = Object.getOwnPropertyNames || function(o) {
        var ar = [];
        for (var k in o)
          if (Object.prototype.hasOwnProperty.call(o, k))
            ar[ar.length] = k;
        return ar;
      };
      return ownKeys(o);
    };
    return function(mod) {
      if (mod && mod.__esModule)
        return mod;
      var result = {};
      if (mod != null) {
        for (var k = ownKeys(mod), i = 0;i < k.length; i++)
          if (k[i] !== "default")
            __createBinding(result, mod, k[i]);
      }
      __setModuleDefault(result, mod);
      return result;
    };
  }();
  var __importDefault = exports && exports.__importDefault || function(mod) {
    return mod && mod.__esModule ? mod : { default: mod };
  };
  Object.defineProperty(exports, "__esModule", { value: true });
  exports.CancellationTokenSource = exports.CancellationToken = undefined;
  var ral_1 = __importDefault(require_ral());
  var Is = __importStar(require_is());
  var events_1 = require_events();
  var CancellationToken;
  (function(CancellationToken) {
    CancellationToken.None = Object.freeze({
      isCancellationRequested: false,
      onCancellationRequested: events_1.Event.None
    });
    CancellationToken.Cancelled = Object.freeze({
      isCancellationRequested: true,
      onCancellationRequested: events_1.Event.None
    });
    function is(value) {
      const candidate = value;
      return candidate && (candidate === CancellationToken.None || candidate === CancellationToken.Cancelled || Is.boolean(candidate.isCancellationRequested) && !!candidate.onCancellationRequested);
    }
    CancellationToken.is = is;
  })(CancellationToken || (exports.CancellationToken = CancellationToken = {}));
  var shortcutEvent = Object.freeze(function(callback, context) {
    const handle = (0, ral_1.default)().timer.setTimeout(callback.bind(context), 0);
    return { dispose() {
      handle.dispose();
    } };
  });

  class MutableToken {
    _isCancelled = false;
    _emitter;
    cancel() {
      if (!this._isCancelled) {
        this._isCancelled = true;
        if (this._emitter) {
          this._emitter.fire(undefined);
          this.dispose();
        }
      }
    }
    get isCancellationRequested() {
      return this._isCancelled;
    }
    get onCancellationRequested() {
      if (this._isCancelled) {
        return shortcutEvent;
      }
      if (!this._emitter) {
        this._emitter = new events_1.Emitter;
      }
      return this._emitter.event;
    }
    dispose() {
      if (this._emitter) {
        this._emitter.dispose();
        this._emitter = undefined;
      }
    }
  }

  class CancellationTokenSource {
    _token;
    get token() {
      if (!this._token) {
        this._token = new MutableToken;
      }
      return this._token;
    }
    cancel() {
      if (!this._token) {
        this._token = CancellationToken.Cancelled;
      } else if (this._token instanceof MutableToken) {
        this._token.cancel();
      }
    }
    dispose() {
      if (!this._token) {
        this._token = CancellationToken.None;
      } else if (this._token instanceof MutableToken) {
        this._token.dispose();
      }
    }
  }
  exports.CancellationTokenSource = CancellationTokenSource;
});

// node_modules/.bun/vscode-jsonrpc@10.0.2/node_modules/vscode-jsonrpc/lib/common/sharedArrayCancellation.js
var require_sharedArrayCancellation = __commonJS(function(exports) {
  Object.defineProperty(exports, "__esModule", { value: true });
  exports.SharedArrayReceiverStrategy = exports.SharedArraySenderStrategy = undefined;
  var cancellation_1 = require_cancellation();
  var CancellationState;
  (function(CancellationState) {
    CancellationState.Continue = 0;
    CancellationState.Cancelled = 1;
  })(CancellationState || (CancellationState = {}));

  class SharedArraySenderStrategy {
    buffers;
    constructor() {
      this.buffers = new Map;
    }
    enableCancellation(request) {
      if (request.id === null) {
        return;
      }
      const buffer = new SharedArrayBuffer(4);
      const data = new Int32Array(buffer, 0, 1);
      data[0] = CancellationState.Continue;
      this.buffers.set(request.id, buffer);
      request.$cancellationData = buffer;
    }
    async sendCancellation(_conn, id) {
      const buffer = this.buffers.get(id);
      if (buffer === undefined) {
        return;
      }
      const data = new Int32Array(buffer, 0, 1);
      Atomics.store(data, 0, CancellationState.Cancelled);
    }
    cleanup(id) {
      this.buffers.delete(id);
    }
    dispose() {
      this.buffers.clear();
    }
  }
  exports.SharedArraySenderStrategy = SharedArraySenderStrategy;

  class SharedArrayBufferCancellationToken {
    data;
    constructor(buffer) {
      this.data = new Int32Array(buffer, 0, 1);
    }
    get isCancellationRequested() {
      return Atomics.load(this.data, 0) === CancellationState.Cancelled;
    }
    get onCancellationRequested() {
      throw new Error(`Cancellation over SharedArrayBuffer doesn't support cancellation events`);
    }
  }

  class SharedArrayBufferCancellationTokenSource {
    token;
    constructor(buffer) {
      this.token = new SharedArrayBufferCancellationToken(buffer);
    }
    cancel() {}
    dispose() {}
  }

  class SharedArrayReceiverStrategy {
    kind = "request";
    createCancellationTokenSource(request) {
      const buffer = request.$cancellationData;
      if (buffer === undefined) {
        return new cancellation_1.CancellationTokenSource;
      }
      return new SharedArrayBufferCancellationTokenSource(buffer);
    }
  }
  exports.SharedArrayReceiverStrategy = SharedArrayReceiverStrategy;
});

// node_modules/.bun/vscode-jsonrpc@10.0.2/node_modules/vscode-jsonrpc/lib/common/semaphore.js
var require_semaphore = __commonJS(function(exports) {
  var __importDefault = exports && exports.__importDefault || function(mod) {
    return mod && mod.__esModule ? mod : { default: mod };
  };
  Object.defineProperty(exports, "__esModule", { value: true });
  exports.Semaphore = undefined;
  var ral_1 = __importDefault(require_ral());

  class Semaphore {
    _capacity;
    _active;
    _waiting;
    constructor(capacity = 1) {
      if (capacity <= 0) {
        throw new Error("Capacity must be greater than 0");
      }
      this._capacity = capacity;
      this._active = 0;
      this._waiting = [];
    }
    lock(thunk) {
      return new Promise((resolve, reject) => {
        this._waiting.push({ thunk, resolve, reject });
        this.runNext();
      });
    }
    get active() {
      return this._active;
    }
    runNext() {
      if (this._waiting.length === 0 || this._active === this._capacity) {
        return;
      }
      (0, ral_1.default)().timer.setImmediate(() => this.doRunNext());
    }
    doRunNext() {
      if (this._waiting.length === 0 || this._active === this._capacity) {
        return;
      }
      const next = this._waiting.shift();
      this._active++;
      if (this._active > this._capacity) {
        throw new Error(`Too many thunks active`);
      }
      try {
        Promise.resolve(next.thunk()).then((value) => {
          this._active--;
          next.resolve(value);
          this.runNext();
        }, (err) => {
          this._active--;
          next.reject(err);
          this.runNext();
        });
      } catch (err) {
        this._active--;
        next.reject(err);
        this.runNext();
      }
    }
  }
  exports.Semaphore = Semaphore;
});

// node_modules/.bun/vscode-jsonrpc@10.0.2/node_modules/vscode-jsonrpc/lib/common/messageReader.js
var require_messageReader = __commonJS(function(exports) {
  var __createBinding = exports && exports.__createBinding || (Object.create ? function(o, m, k, k2) {
    if (k2 === undefined)
      k2 = k;
    var desc = Object.getOwnPropertyDescriptor(m, k);
    if (!desc || ("get" in desc ? !m.__esModule : desc.writable || desc.configurable)) {
      desc = { enumerable: true, get: function() {
        return m[k];
      } };
    }
    Object.defineProperty(o, k2, desc);
  } : function(o, m, k, k2) {
    if (k2 === undefined)
      k2 = k;
    o[k2] = m[k];
  });
  var __setModuleDefault = exports && exports.__setModuleDefault || (Object.create ? function(o, v) {
    Object.defineProperty(o, "default", { enumerable: true, value: v });
  } : function(o, v) {
    o["default"] = v;
  });
  var __importStar = exports && exports.__importStar || function() {
    var ownKeys = function(o) {
      ownKeys = Object.getOwnPropertyNames || function(o) {
        var ar = [];
        for (var k in o)
          if (Object.prototype.hasOwnProperty.call(o, k))
            ar[ar.length] = k;
        return ar;
      };
      return ownKeys(o);
    };
    return function(mod) {
      if (mod && mod.__esModule)
        return mod;
      var result = {};
      if (mod != null) {
        for (var k = ownKeys(mod), i = 0;i < k.length; i++)
          if (k[i] !== "default")
            __createBinding(result, mod, k[i]);
      }
      __setModuleDefault(result, mod);
      return result;
    };
  }();
  var __importDefault = exports && exports.__importDefault || function(mod) {
    return mod && mod.__esModule ? mod : { default: mod };
  };
  Object.defineProperty(exports, "__esModule", { value: true });
  exports.ReadableStreamMessageReader = exports.AbstractMessageReader = exports.MessageReader = undefined;
  var ral_1 = __importDefault(require_ral());
  var Is = __importStar(require_is());
  var events_1 = require_events();
  var semaphore_1 = require_semaphore();
  var MessageReader;
  (function(MessageReader) {
    function is(value) {
      const candidate = value;
      return candidate && Is.func(candidate.listen) && Is.func(candidate.dispose) && Is.func(candidate.onError) && Is.func(candidate.onClose) && Is.func(candidate.onPartialMessage);
    }
    MessageReader.is = is;
  })(MessageReader || (exports.MessageReader = MessageReader = {}));

  class AbstractMessageReader {
    errorEmitter;
    closeEmitter;
    partialMessageEmitter;
    constructor() {
      this.errorEmitter = new events_1.Emitter;
      this.closeEmitter = new events_1.Emitter;
      this.partialMessageEmitter = new events_1.Emitter;
    }
    dispose() {
      this.errorEmitter.dispose();
      this.closeEmitter.dispose();
      this.partialMessageEmitter.dispose();
    }
    get onError() {
      return this.errorEmitter.event;
    }
    fireError(error) {
      this.errorEmitter.fire(this.asError(error));
    }
    get onClose() {
      return this.closeEmitter.event;
    }
    fireClose() {
      this.closeEmitter.fire(undefined);
    }
    get onPartialMessage() {
      return this.partialMessageEmitter.event;
    }
    firePartialMessage(info) {
      this.partialMessageEmitter.fire(info);
    }
    asError(error) {
      if (error instanceof Error) {
        return error;
      } else {
        return new Error(`Reader received error. Reason: ${Is.string(error.message) ? error.message : "unknown"}`);
      }
    }
  }
  exports.AbstractMessageReader = AbstractMessageReader;
  var ResolvedMessageReaderOptions;
  (function(ResolvedMessageReaderOptions) {
    function fromOptions(options) {
      let charset;
      let result;
      let contentDecoder;
      const contentDecoders = new Map;
      let contentTypeDecoder;
      const contentTypeDecoders = new Map;
      if (options === undefined || typeof options === "string") {
        charset = options ?? "utf-8";
      } else {
        charset = options.charset ?? "utf-8";
        if (options.contentDecoder !== undefined) {
          contentDecoder = options.contentDecoder;
          contentDecoders.set(contentDecoder.name, contentDecoder);
        }
        if (options.contentDecoders !== undefined) {
          for (const decoder of options.contentDecoders) {
            contentDecoders.set(decoder.name, decoder);
          }
        }
        if (options.contentTypeDecoder !== undefined) {
          contentTypeDecoder = options.contentTypeDecoder;
          contentTypeDecoders.set(contentTypeDecoder.name, contentTypeDecoder);
        }
        if (options.contentTypeDecoders !== undefined) {
          for (const decoder of options.contentTypeDecoders) {
            contentTypeDecoders.set(decoder.name, decoder);
          }
        }
      }
      if (contentTypeDecoder === undefined) {
        contentTypeDecoder = (0, ral_1.default)().applicationJson.decoder;
        contentTypeDecoders.set(contentTypeDecoder.name, contentTypeDecoder);
      }
      return { charset, contentDecoder, contentDecoders, contentTypeDecoder, contentTypeDecoders };
    }
    ResolvedMessageReaderOptions.fromOptions = fromOptions;
  })(ResolvedMessageReaderOptions || (ResolvedMessageReaderOptions = {}));

  class ReadableStreamMessageReader extends AbstractMessageReader {
    readable;
    options;
    callback;
    nextMessageLength;
    messageToken;
    buffer;
    partialMessageTimer;
    _partialMessageTimeout;
    readSemaphore;
    constructor(readable, options) {
      super();
      this.readable = readable;
      this.options = ResolvedMessageReaderOptions.fromOptions(options);
      this.buffer = (0, ral_1.default)().messageBuffer.create(this.options.charset);
      this._partialMessageTimeout = 1e4;
      this.nextMessageLength = -1;
      this.messageToken = 0;
      this.readSemaphore = new semaphore_1.Semaphore(1);
    }
    set partialMessageTimeout(timeout) {
      this._partialMessageTimeout = timeout;
    }
    get partialMessageTimeout() {
      return this._partialMessageTimeout;
    }
    listen(callback) {
      this.nextMessageLength = -1;
      this.messageToken = 0;
      this.partialMessageTimer = undefined;
      this.callback = callback;
      const result = this.readable.onData((data) => {
        this.onData(data);
      });
      this.readable.onError((error) => this.fireError(error));
      this.readable.onClose(() => this.fireClose());
      return result;
    }
    onData(data) {
      try {
        this.buffer.append(data);
        while (true) {
          if (this.nextMessageLength === -1) {
            const headers = this.buffer.tryReadHeaders(true);
            if (!headers) {
              return;
            }
            const contentLength = headers.get("content-length");
            if (!contentLength) {
              this.fireError(new Error(`Header must provide a Content-Length property.
${JSON.stringify(Object.fromEntries(headers))}`));
              return;
            }
            const length = parseInt(contentLength);
            if (isNaN(length)) {
              this.fireError(new Error(`Content-Length value must be a number. Got ${contentLength}`));
              return;
            }
            this.nextMessageLength = length;
          }
          const body = this.buffer.tryReadBody(this.nextMessageLength);
          if (body === undefined) {
            this.setPartialMessageTimer();
            return;
          }
          this.clearPartialMessageTimer();
          this.nextMessageLength = -1;
          this.readSemaphore.lock(async () => {
            const bytes = this.options.contentDecoder !== undefined ? await this.options.contentDecoder.decode(body) : body;
            const message = await this.options.contentTypeDecoder.decode(bytes, this.options);
            this.callback(message);
          }).catch((error) => {
            this.fireError(error);
          });
        }
      } catch (error) {
        this.fireError(error);
      }
    }
    clearPartialMessageTimer() {
      if (this.partialMessageTimer) {
        this.partialMessageTimer.dispose();
        this.partialMessageTimer = undefined;
      }
    }
    setPartialMessageTimer() {
      this.clearPartialMessageTimer();
      if (this._partialMessageTimeout <= 0) {
        return;
      }
      this.partialMessageTimer = (0, ral_1.default)().timer.setTimeout((token, timeout) => {
        this.partialMessageTimer = undefined;
        if (token === this.messageToken) {
          this.firePartialMessage({ messageToken: token, waitingTime: timeout });
          this.setPartialMessageTimer();
        }
      }, this._partialMessageTimeout, this.messageToken, this._partialMessageTimeout);
    }
  }
  exports.ReadableStreamMessageReader = ReadableStreamMessageReader;
});

// node_modules/.bun/vscode-jsonrpc@10.0.2/node_modules/vscode-jsonrpc/lib/common/messageWriter.js
var require_messageWriter = __commonJS(function(exports) {
  var __createBinding = exports && exports.__createBinding || (Object.create ? function(o, m, k, k2) {
    if (k2 === undefined)
      k2 = k;
    var desc = Object.getOwnPropertyDescriptor(m, k);
    if (!desc || ("get" in desc ? !m.__esModule : desc.writable || desc.configurable)) {
      desc = { enumerable: true, get: function() {
        return m[k];
      } };
    }
    Object.defineProperty(o, k2, desc);
  } : function(o, m, k, k2) {
    if (k2 === undefined)
      k2 = k;
    o[k2] = m[k];
  });
  var __setModuleDefault = exports && exports.__setModuleDefault || (Object.create ? function(o, v) {
    Object.defineProperty(o, "default", { enumerable: true, value: v });
  } : function(o, v) {
    o["default"] = v;
  });
  var __importStar = exports && exports.__importStar || function() {
    var ownKeys = function(o) {
      ownKeys = Object.getOwnPropertyNames || function(o) {
        var ar = [];
        for (var k in o)
          if (Object.prototype.hasOwnProperty.call(o, k))
            ar[ar.length] = k;
        return ar;
      };
      return ownKeys(o);
    };
    return function(mod) {
      if (mod && mod.__esModule)
        return mod;
      var result = {};
      if (mod != null) {
        for (var k = ownKeys(mod), i = 0;i < k.length; i++)
          if (k[i] !== "default")
            __createBinding(result, mod, k[i]);
      }
      __setModuleDefault(result, mod);
      return result;
    };
  }();
  var __importDefault = exports && exports.__importDefault || function(mod) {
    return mod && mod.__esModule ? mod : { default: mod };
  };
  Object.defineProperty(exports, "__esModule", { value: true });
  exports.WriteableStreamMessageWriter = exports.AbstractMessageWriter = exports.MessageWriter = undefined;
  var ral_1 = __importDefault(require_ral());
  var Is = __importStar(require_is());
  var semaphore_1 = require_semaphore();
  var events_1 = require_events();
  var ContentLength = "Content-Length: ";
  var CRLF = `\r
`;
  var MessageWriter;
  (function(MessageWriter) {
    function is(value) {
      const candidate = value;
      return candidate && Is.func(candidate.dispose) && Is.func(candidate.onClose) && Is.func(candidate.onError) && Is.func(candidate.write);
    }
    MessageWriter.is = is;
  })(MessageWriter || (exports.MessageWriter = MessageWriter = {}));

  class AbstractMessageWriter {
    errorEmitter;
    closeEmitter;
    constructor() {
      this.errorEmitter = new events_1.Emitter;
      this.closeEmitter = new events_1.Emitter;
    }
    dispose() {
      this.errorEmitter.dispose();
      this.closeEmitter.dispose();
    }
    get onError() {
      return this.errorEmitter.event;
    }
    fireError(error, message, count) {
      this.errorEmitter.fire([this.asError(error), message, count]);
    }
    get onClose() {
      return this.closeEmitter.event;
    }
    fireClose() {
      this.closeEmitter.fire(undefined);
    }
    asError(error) {
      if (error instanceof Error) {
        return error;
      } else {
        return new Error(`Writer received error. Reason: ${Is.string(error.message) ? error.message : "unknown"}`);
      }
    }
  }
  exports.AbstractMessageWriter = AbstractMessageWriter;
  var ResolvedMessageWriterOptions;
  (function(ResolvedMessageWriterOptions) {
    function fromOptions(options) {
      if (options === undefined || typeof options === "string") {
        return { charset: options ?? "utf-8", contentTypeEncoder: (0, ral_1.default)().applicationJson.encoder };
      } else {
        return { charset: options.charset ?? "utf-8", contentEncoder: options.contentEncoder, contentTypeEncoder: options.contentTypeEncoder ?? (0, ral_1.default)().applicationJson.encoder };
      }
    }
    ResolvedMessageWriterOptions.fromOptions = fromOptions;
  })(ResolvedMessageWriterOptions || (ResolvedMessageWriterOptions = {}));

  class WriteableStreamMessageWriter extends AbstractMessageWriter {
    writable;
    options;
    errorCount;
    writeSemaphore;
    constructor(writable, options) {
      super();
      this.writable = writable;
      this.options = ResolvedMessageWriterOptions.fromOptions(options);
      this.errorCount = 0;
      this.writeSemaphore = new semaphore_1.Semaphore(1);
      this.writable.onError((error) => this.fireError(error));
      this.writable.onClose(() => this.fireClose());
    }
    async write(msg) {
      return this.writeSemaphore.lock(async () => {
        const payload = this.options.contentTypeEncoder.encode(msg, this.options).then((buffer) => {
          if (this.options.contentEncoder !== undefined) {
            return this.options.contentEncoder.encode(buffer);
          } else {
            return buffer;
          }
        });
        return payload.then((buffer) => {
          const headers = [];
          headers.push(ContentLength, buffer.byteLength.toString(), CRLF);
          headers.push(CRLF);
          return this.doWrite(msg, headers, buffer);
        }, (error) => {
          this.fireError(error);
          throw error;
        });
      });
    }
    async doWrite(msg, headers, data) {
      try {
        await this.writable.write(headers.join(""), "ascii");
        return this.writable.write(data);
      } catch (error) {
        this.handleError(error, msg);
        return Promise.reject(error);
      }
    }
    handleError(error, msg) {
      this.errorCount++;
      this.fireError(error, msg, this.errorCount);
    }
    end() {
      this.writable.end();
    }
  }
  exports.WriteableStreamMessageWriter = WriteableStreamMessageWriter;
});

// node_modules/.bun/vscode-jsonrpc@10.0.2/node_modules/vscode-jsonrpc/lib/common/messageBuffer.js
var require_messageBuffer = __commonJS(function(exports) {
  Object.defineProperty(exports, "__esModule", { value: true });
  exports.AbstractMessageBuffer = undefined;
  var CR = 13;
  var LF = 10;
  var CRLF = `\r
`;

  class AbstractMessageBuffer {
    _encoding;
    _chunks;
    _totalLength;
    constructor(encoding = "utf-8") {
      this._encoding = encoding;
      this._chunks = [];
      this._totalLength = 0;
    }
    get encoding() {
      return this._encoding;
    }
    append(chunk) {
      const toAppend = typeof chunk === "string" ? this.fromString(chunk, this._encoding) : chunk;
      this._chunks.push(toAppend);
      this._totalLength += toAppend.byteLength;
    }
    tryReadHeaders(lowerCaseKeys = false) {
      if (this._chunks.length === 0) {
        return;
      }
      let state = 0;
      let chunkIndex = 0;
      let offset = 0;
      let chunkBytesRead = 0;
      row:
        while (chunkIndex < this._chunks.length) {
          const chunk = this._chunks[chunkIndex];
          offset = 0;
          while (offset < chunk.length) {
            const value = chunk[offset];
            switch (value) {
              case CR:
                switch (state) {
                  case 0:
                    state = 1;
                    break;
                  case 2:
                    state = 3;
                    break;
                  default:
                    state = 0;
                }
                break;
              case LF:
                switch (state) {
                  case 1:
                    state = 2;
                    break;
                  case 3:
                    state = 4;
                    offset++;
                    break row;
                  default:
                    state = 0;
                }
                break;
              default:
                state = 0;
            }
            offset++;
          }
          chunkBytesRead += chunk.byteLength;
          chunkIndex++;
        }
      if (state !== 4) {
        return;
      }
      const buffer = this._read(chunkBytesRead + offset);
      const result = new Map;
      const headers = this.toString(buffer, "ascii").split(CRLF);
      if (headers.length < 2) {
        return result;
      }
      for (let i = 0;i < headers.length - 2; i++) {
        const header = headers[i];
        const index = header.indexOf(":");
        if (index === -1) {
          throw new Error(`Message header must separate key and value using ':'
${header}`);
        }
        const key = header.substr(0, index);
        const value = header.substr(index + 1).trim();
        result.set(lowerCaseKeys ? key.toLowerCase() : key, value);
      }
      return result;
    }
    tryReadBody(length) {
      if (this._totalLength < length) {
        return;
      }
      return this._read(length);
    }
    get numberOfBytes() {
      return this._totalLength;
    }
    _read(byteCount) {
      if (byteCount === 0) {
        return this.emptyBuffer();
      }
      if (byteCount > this._totalLength) {
        throw new Error(`Cannot read so many bytes!`);
      }
      if (this._chunks[0].byteLength === byteCount) {
        const chunk = this._chunks[0];
        this._chunks.shift();
        this._totalLength -= byteCount;
        return this.asNative(chunk);
      }
      if (this._chunks[0].byteLength > byteCount) {
        const chunk = this._chunks[0];
        const result = this.asNative(chunk, byteCount);
        this._chunks[0] = chunk.slice(byteCount);
        this._totalLength -= byteCount;
        return result;
      }
      const result = this.allocNative(byteCount);
      let resultOffset = 0;
      const chunkIndex = 0;
      while (byteCount > 0) {
        const chunk = this._chunks[chunkIndex];
        if (chunk.byteLength > byteCount) {
          const chunkPart = chunk.slice(0, byteCount);
          result.set(chunkPart, resultOffset);
          resultOffset += byteCount;
          this._chunks[chunkIndex] = chunk.slice(byteCount);
          this._totalLength -= byteCount;
          byteCount -= byteCount;
        } else {
          result.set(chunk, resultOffset);
          resultOffset += chunk.byteLength;
          this._chunks.shift();
          this._totalLength -= chunk.byteLength;
          byteCount -= chunk.byteLength;
        }
      }
      return result;
    }
  }
  exports.AbstractMessageBuffer = AbstractMessageBuffer;
});

// node_modules/.bun/vscode-jsonrpc@10.0.2/node_modules/vscode-jsonrpc/lib/common/connection.js
var require_connection = __commonJS(function(exports) {
  var __createBinding = exports && exports.__createBinding || (Object.create ? function(o, m, k, k2) {
    if (k2 === undefined)
      k2 = k;
    var desc = Object.getOwnPropertyDescriptor(m, k);
    if (!desc || ("get" in desc ? !m.__esModule : desc.writable || desc.configurable)) {
      desc = { enumerable: true, get: function() {
        return m[k];
      } };
    }
    Object.defineProperty(o, k2, desc);
  } : function(o, m, k, k2) {
    if (k2 === undefined)
      k2 = k;
    o[k2] = m[k];
  });
  var __setModuleDefault = exports && exports.__setModuleDefault || (Object.create ? function(o, v) {
    Object.defineProperty(o, "default", { enumerable: true, value: v });
  } : function(o, v) {
    o["default"] = v;
  });
  var __importStar = exports && exports.__importStar || function() {
    var ownKeys = function(o) {
      ownKeys = Object.getOwnPropertyNames || function(o) {
        var ar = [];
        for (var k in o)
          if (Object.prototype.hasOwnProperty.call(o, k))
            ar[ar.length] = k;
        return ar;
      };
      return ownKeys(o);
    };
    return function(mod) {
      if (mod && mod.__esModule)
        return mod;
      var result = {};
      if (mod != null) {
        for (var k = ownKeys(mod), i = 0;i < k.length; i++)
          if (k[i] !== "default")
            __createBinding(result, mod, k[i]);
      }
      __setModuleDefault(result, mod);
      return result;
    };
  }();
  var __importDefault = exports && exports.__importDefault || function(mod) {
    return mod && mod.__esModule ? mod : { default: mod };
  };
  Object.defineProperty(exports, "__esModule", { value: true });
  exports.ConnectionOptions = exports.MessageStrategy = exports.CancellationStrategy = exports.CancellationSenderStrategy = exports.CancellationReceiverStrategy = exports.RequestCancellationReceiverStrategy = exports.IdCancellationReceiverStrategy = exports.ConnectionStrategy = exports.ConnectionError = exports.ConnectionErrors = exports.LogTraceNotification = exports.SetTraceNotification = exports.TraceFormat = exports.TraceValues = exports.TraceValue = exports.Trace = exports.NullLogger = exports.ProgressType = exports.ProgressToken = undefined;
  exports.createMessageConnection = createMessageConnection;
  var ral_1 = __importDefault(require_ral());
  var Is = __importStar(require_is());
  var messages_1 = require_messages();
  var linkedMap_1 = require_linkedMap();
  var events_1 = require_events();
  var cancellation_1 = require_cancellation();
  var CancelNotification;
  (function(CancelNotification) {
    CancelNotification.type = new messages_1.NotificationType("$/cancelRequest");
  })(CancelNotification || (CancelNotification = {}));
  var ProgressToken;
  (function(ProgressToken) {
    function is(value) {
      return typeof value === "string" || typeof value === "number";
    }
    ProgressToken.is = is;
  })(ProgressToken || (exports.ProgressToken = ProgressToken = {}));
  var ProgressNotification;
  (function(ProgressNotification) {
    ProgressNotification.type = new messages_1.NotificationType("$/progress");
  })(ProgressNotification || (ProgressNotification = {}));

  class ProgressType {
    __;
    _pr;
    constructor() {}
  }
  exports.ProgressType = ProgressType;
  var StarRequestHandler;
  (function(StarRequestHandler) {
    function is(value) {
      return Is.func(value);
    }
    StarRequestHandler.is = is;
  })(StarRequestHandler || (StarRequestHandler = {}));
  exports.NullLogger = Object.freeze({
    error: () => {},
    warn: () => {},
    info: () => {},
    log: () => {}
  });
  var Trace;
  (function(Trace) {
    Trace[Trace["Off"] = 0] = "Off";
    Trace[Trace["Messages"] = 1] = "Messages";
    Trace[Trace["Compact"] = 2] = "Compact";
    Trace[Trace["Verbose"] = 3] = "Verbose";
  })(Trace || (exports.Trace = Trace = {}));
  var TraceValue;
  (function(TraceValue) {
    TraceValue.Off = "off";
    TraceValue.Messages = "messages";
    TraceValue.Compact = "compact";
    TraceValue.Verbose = "verbose";
  })(TraceValue || (exports.TraceValue = TraceValue = {}));
  exports.TraceValues = TraceValue;
  (function(Trace) {
    function fromString(value) {
      if (!Is.string(value)) {
        return Trace.Off;
      }
      value = value.toLowerCase();
      switch (value) {
        case "off":
          return Trace.Off;
        case "messages":
          return Trace.Messages;
        case "compact":
          return Trace.Compact;
        case "verbose":
          return Trace.Verbose;
        default:
          return Trace.Off;
      }
    }
    Trace.fromString = fromString;
    function toString(value) {
      switch (value) {
        case Trace.Off:
          return "off";
        case Trace.Messages:
          return "messages";
        case Trace.Compact:
          return "compact";
        case Trace.Verbose:
          return "verbose";
        default:
          return "off";
      }
    }
    Trace.toString = toString;
  })(Trace || (exports.Trace = Trace = {}));
  var TraceFormat;
  (function(TraceFormat) {
    TraceFormat["Text"] = "text";
    TraceFormat["JSON"] = "json";
  })(TraceFormat || (exports.TraceFormat = TraceFormat = {}));
  (function(TraceFormat) {
    function fromString(value) {
      if (!Is.string(value)) {
        return TraceFormat.Text;
      }
      value = value.toLowerCase();
      if (value === "json") {
        return TraceFormat.JSON;
      } else {
        return TraceFormat.Text;
      }
    }
    TraceFormat.fromString = fromString;
  })(TraceFormat || (exports.TraceFormat = TraceFormat = {}));
  var SetTraceNotification;
  (function(SetTraceNotification) {
    SetTraceNotification.type = new messages_1.NotificationType("$/setTrace");
  })(SetTraceNotification || (exports.SetTraceNotification = SetTraceNotification = {}));
  var LogTraceNotification;
  (function(LogTraceNotification) {
    LogTraceNotification.type = new messages_1.NotificationType("$/logTrace");
  })(LogTraceNotification || (exports.LogTraceNotification = LogTraceNotification = {}));
  var ConnectionErrors;
  (function(ConnectionErrors) {
    ConnectionErrors[ConnectionErrors["Closed"] = 1] = "Closed";
    ConnectionErrors[ConnectionErrors["Disposed"] = 2] = "Disposed";
    ConnectionErrors[ConnectionErrors["AlreadyListening"] = 3] = "AlreadyListening";
  })(ConnectionErrors || (exports.ConnectionErrors = ConnectionErrors = {}));

  class ConnectionError extends Error {
    code;
    constructor(code, message) {
      super(message);
      this.code = code;
      Object.setPrototypeOf(this, ConnectionError.prototype);
    }
  }
  exports.ConnectionError = ConnectionError;
  var ConnectionStrategy;
  (function(ConnectionStrategy) {
    function is(value) {
      const candidate = value;
      return candidate && Is.func(candidate.cancelUndispatched);
    }
    ConnectionStrategy.is = is;
  })(ConnectionStrategy || (exports.ConnectionStrategy = ConnectionStrategy = {}));
  var IdCancellationReceiverStrategy;
  (function(IdCancellationReceiverStrategy) {
    function is(value) {
      const candidate = value;
      return candidate && (candidate.kind === undefined || candidate.kind === "id") && Is.func(candidate.createCancellationTokenSource) && (candidate.dispose === undefined || Is.func(candidate.dispose));
    }
    IdCancellationReceiverStrategy.is = is;
  })(IdCancellationReceiverStrategy || (exports.IdCancellationReceiverStrategy = IdCancellationReceiverStrategy = {}));
  var RequestCancellationReceiverStrategy;
  (function(RequestCancellationReceiverStrategy) {
    function is(value) {
      const candidate = value;
      return candidate && candidate.kind === "request" && Is.func(candidate.createCancellationTokenSource) && (candidate.dispose === undefined || Is.func(candidate.dispose));
    }
    RequestCancellationReceiverStrategy.is = is;
  })(RequestCancellationReceiverStrategy || (exports.RequestCancellationReceiverStrategy = RequestCancellationReceiverStrategy = {}));
  var CancellationReceiverStrategy;
  (function(CancellationReceiverStrategy) {
    CancellationReceiverStrategy.Message = Object.freeze({
      createCancellationTokenSource(_) {
        return new cancellation_1.CancellationTokenSource;
      }
    });
    function is(value) {
      return IdCancellationReceiverStrategy.is(value) || RequestCancellationReceiverStrategy.is(value);
    }
    CancellationReceiverStrategy.is = is;
  })(CancellationReceiverStrategy || (exports.CancellationReceiverStrategy = CancellationReceiverStrategy = {}));
  var CancellationSenderStrategy;
  (function(CancellationSenderStrategy) {
    CancellationSenderStrategy.Message = Object.freeze({
      sendCancellation(conn, id) {
        return conn.sendNotification(CancelNotification.type, { id });
      },
      cleanup(_) {}
    });
    function is(value) {
      const candidate = value;
      return candidate && Is.func(candidate.sendCancellation) && Is.func(candidate.cleanup);
    }
    CancellationSenderStrategy.is = is;
  })(CancellationSenderStrategy || (exports.CancellationSenderStrategy = CancellationSenderStrategy = {}));
  var CancellationStrategy;
  (function(CancellationStrategy) {
    CancellationStrategy.Message = Object.freeze({
      receiver: CancellationReceiverStrategy.Message,
      sender: CancellationSenderStrategy.Message
    });
    function is(value) {
      const candidate = value;
      return candidate && CancellationReceiverStrategy.is(candidate.receiver) && CancellationSenderStrategy.is(candidate.sender);
    }
    CancellationStrategy.is = is;
  })(CancellationStrategy || (exports.CancellationStrategy = CancellationStrategy = {}));
  var MessageStrategy;
  (function(MessageStrategy) {
    function is(value) {
      const candidate = value;
      return candidate && Is.func(candidate.handleMessage);
    }
    MessageStrategy.is = is;
  })(MessageStrategy || (exports.MessageStrategy = MessageStrategy = {}));
  var ConnectionOptions;
  (function(ConnectionOptions) {
    function is(value) {
      const candidate = value;
      return candidate && (CancellationStrategy.is(candidate.cancellationStrategy) || ConnectionStrategy.is(candidate.connectionStrategy) || MessageStrategy.is(candidate.messageStrategy) || Is.number(candidate.maxParallelism));
    }
    ConnectionOptions.is = is;
  })(ConnectionOptions || (exports.ConnectionOptions = ConnectionOptions = {}));
  var ConnectionState;
  (function(ConnectionState) {
    ConnectionState[ConnectionState["New"] = 1] = "New";
    ConnectionState[ConnectionState["Listening"] = 2] = "Listening";
    ConnectionState[ConnectionState["Closed"] = 3] = "Closed";
    ConnectionState[ConnectionState["Disposed"] = 4] = "Disposed";
  })(ConnectionState || (ConnectionState = {}));
  function createMessageConnection(messageReader, messageWriter, _logger, options) {
    const logger = _logger !== undefined ? _logger : exports.NullLogger;
    let sequenceNumber = 0;
    let notificationSequenceNumber = 0;
    let unknownResponseSequenceNumber = 0;
    const version = "2.0";
    const maxParallelism = options?.maxParallelism ?? -1;
    let inFlight = 0;
    let starRequestHandler = undefined;
    const requestHandlers = new Map;
    let starNotificationHandler = undefined;
    const notificationHandlers = new Map;
    const progressHandlers = new Map;
    let timer;
    let messageQueue = new linkedMap_1.LinkedMap;
    let responsePromises = new Map;
    let knownCanceledRequests = new Set;
    let requestTokens = new Map;
    let trace = Trace.Off;
    let traceFormat = TraceFormat.Text;
    let tracer;
    let state = ConnectionState.New;
    const errorEmitter = new events_1.Emitter;
    const closeEmitter = new events_1.Emitter;
    const unhandledNotificationEmitter = new events_1.Emitter;
    const unhandledProgressEmitter = new events_1.Emitter;
    const disposeEmitter = new events_1.Emitter;
    const cancellationStrategy = options && options.cancellationStrategy ? options.cancellationStrategy : CancellationStrategy.Message;
    function cancelUndispatched(_message) {
      return;
    }
    function isListening() {
      return state === ConnectionState.Listening;
    }
    function isClosed() {
      return state === ConnectionState.Closed;
    }
    function isDisposed() {
      return state === ConnectionState.Disposed;
    }
    function closeHandler() {
      if (state === ConnectionState.New || state === ConnectionState.Listening) {
        state = ConnectionState.Closed;
        closeEmitter.fire(undefined);
      }
    }
    function readErrorHandler(error) {
      errorEmitter.fire([error, undefined, undefined]);
    }
    function writeErrorHandler(data) {
      errorEmitter.fire(data);
    }
    messageReader.onClose(closeHandler);
    messageReader.onError(readErrorHandler);
    messageWriter.onClose(closeHandler);
    messageWriter.onError(writeErrorHandler);
    function createRequestQueueKey(id) {
      if (id === null) {
        throw new Error(`Can't send requests with id null since the response can't be correlated.`);
      }
      return "req-" + id.toString();
    }
    function createResponseQueueKey(id) {
      if (id === null) {
        return "res-unknown-" + (++unknownResponseSequenceNumber).toString();
      } else {
        return "res-" + id.toString();
      }
    }
    function createNotificationQueueKey() {
      return "not-" + (++notificationSequenceNumber).toString();
    }
    function addMessageToQueue(queue, message) {
      if (messages_1.Message.isRequest(message)) {
        queue.set(createRequestQueueKey(message.id), message);
      } else if (messages_1.Message.isResponse(message)) {
        if (maxParallelism === -1) {
          queue.set(createResponseQueueKey(message.id), message);
        } else {
          handleResponse(message);
        }
      } else {
        queue.set(createNotificationQueueKey(), message);
      }
    }
    function triggerMessageQueue() {
      if (timer || messageQueue.size === 0) {
        return;
      }
      if (maxParallelism !== -1 && inFlight >= maxParallelism) {
        return;
      }
      timer = (0, ral_1.default)().timer.setImmediate(async () => {
        timer = undefined;
        if (messageQueue.size === 0) {
          return;
        }
        if (maxParallelism !== -1 && inFlight >= maxParallelism) {
          return;
        }
        const message = messageQueue.shift();
        let result;
        try {
          inFlight++;
          const messageStrategy = options?.messageStrategy;
          if (MessageStrategy.is(messageStrategy)) {
            result = messageStrategy.handleMessage(message, handleMessage);
          } else {
            result = handleMessage(message);
          }
        } catch (error) {
          logger.error(`Processing message queue failed: ${error.toString()}`);
        } finally {
          if (result instanceof Promise) {
            result.then(() => {}).catch((error) => {
              logger.error(`Processing message queue failed: ${error.toString()}`);
            }).finally(() => {
              inFlight--;
              triggerMessageQueue();
            });
          } else {
            inFlight--;
          }
          triggerMessageQueue();
        }
      });
    }
    async function handleMessage(message) {
      if (messages_1.Message.isRequest(message)) {
        return handleRequest(message);
      } else if (messages_1.Message.isNotification(message)) {
        return handleNotification(message);
      } else if (messages_1.Message.isResponse(message)) {
        return handleResponse(message);
      } else {
        return handleInvalidMessage(message);
      }
    }
    const callback = (message) => {
      try {
        if (messages_1.Message.isNotification(message) && message.method === CancelNotification.type.method) {
          const cancelId = message.params.id;
          const key = createRequestQueueKey(cancelId);
          const toCancel = messageQueue.get(key);
          if (messages_1.Message.isRequest(toCancel)) {
            const strategy = options?.connectionStrategy;
            const response = strategy && strategy.cancelUndispatched ? strategy.cancelUndispatched(toCancel, cancelUndispatched) : cancelUndispatched(toCancel);
            if (response && (response.error !== undefined || response.result !== undefined)) {
              messageQueue.delete(key);
              requestTokens.delete(cancelId);
              response.id = toCancel.id;
              traceSendingResponse(response, message.method, Date.now());
              messageWriter.write(response).catch(() => logger.error(`Sending response for canceled message failed.`));
              return;
            }
          }
          const cancellationToken = requestTokens.get(cancelId);
          if (cancellationToken !== undefined) {
            cancellationToken.cancel();
            traceReceivedNotification(message);
            return;
          } else {
            knownCanceledRequests.add(cancelId);
          }
        }
        addMessageToQueue(messageQueue, message);
      } finally {
        triggerMessageQueue();
      }
    };
    async function handleRequest(requestMessage) {
      if (isDisposed()) {
        return Promise.resolve();
      }
      function reply(resultOrError, method, startTime) {
        const message = {
          jsonrpc: version,
          id: requestMessage.id
        };
        if (resultOrError instanceof messages_1.ResponseError) {
          message.error = resultOrError.toJson();
        } else {
          message.result = resultOrError === undefined ? null : resultOrError;
        }
        traceSendingResponse(message, method, startTime);
        return messageWriter.write(message);
      }
      function replyError(error, method, startTime) {
        const message = {
          jsonrpc: version,
          id: requestMessage.id,
          error: error.toJson()
        };
        traceSendingResponse(message, method, startTime);
        return messageWriter.write(message);
      }
      traceReceivedRequest(requestMessage);
      const element = requestHandlers.get(requestMessage.method);
      let type;
      let requestHandler;
      if (element) {
        type = element.type;
        requestHandler = element.handler;
      }
      const startTime = Date.now();
      if (requestHandler || starRequestHandler) {
        const tokenKey = requestMessage.id ?? String(Date.now());
        const cancellationSource = IdCancellationReceiverStrategy.is(cancellationStrategy.receiver) ? cancellationStrategy.receiver.createCancellationTokenSource(tokenKey) : cancellationStrategy.receiver.createCancellationTokenSource(requestMessage);
        if (requestMessage.id !== null && knownCanceledRequests.has(requestMessage.id)) {
          cancellationSource.cancel();
        }
        if (requestMessage.id !== null) {
          requestTokens.set(tokenKey, cancellationSource);
        }
        try {
          let handlerResult;
          if (requestHandler) {
            if (requestMessage.params === undefined) {
              if (type !== undefined && type.numberOfParams !== 0) {
                return replyError(new messages_1.ResponseError(messages_1.ErrorCodes.InvalidParams, `Request ${requestMessage.method} defines ${type.numberOfParams} params but received none.`), requestMessage.method, startTime);
              }
              handlerResult = requestHandler(cancellationSource.token);
            } else if (Array.isArray(requestMessage.params)) {
              if (type !== undefined && type.parameterStructures === messages_1.ParameterStructures.byName) {
                return replyError(new messages_1.ResponseError(messages_1.ErrorCodes.InvalidParams, `Request ${requestMessage.method} defines parameters by name but received parameters by position`), requestMessage.method, startTime);
              }
              handlerResult = requestHandler(...requestMessage.params, cancellationSource.token);
            } else {
              if (type !== undefined && type.parameterStructures === messages_1.ParameterStructures.byPosition) {
                return replyError(new messages_1.ResponseError(messages_1.ErrorCodes.InvalidParams, `Request ${requestMessage.method} defines parameters by position but received parameters by name`), requestMessage.method, startTime);
              }
              handlerResult = requestHandler(requestMessage.params, cancellationSource.token);
            }
          } else if (starRequestHandler) {
            handlerResult = starRequestHandler(requestMessage.method, requestMessage.params, cancellationSource.token);
          }
          const resultOrError = await handlerResult;
          await reply(resultOrError, requestMessage.method, startTime);
        } catch (error) {
          if (error instanceof messages_1.ResponseError) {
            await reply(error, requestMessage.method, startTime);
          } else if (error && Is.string(error.message)) {
            await replyError(new messages_1.ResponseError(messages_1.ErrorCodes.InternalError, `Request ${requestMessage.method} failed with message: ${error.message}`), requestMessage.method, startTime);
          } else {
            await replyError(new messages_1.ResponseError(messages_1.ErrorCodes.InternalError, `Request ${requestMessage.method} failed unexpectedly without providing any details.`), requestMessage.method, startTime);
          }
        } finally {
          requestTokens.delete(tokenKey);
        }
      } else {
        await replyError(new messages_1.ResponseError(messages_1.ErrorCodes.MethodNotFound, `Unhandled method ${requestMessage.method}`), requestMessage.method, startTime);
      }
    }
    function handleResponse(responseMessage) {
      if (isDisposed()) {
        return;
      }
      if (responseMessage.id === null) {
        if (responseMessage.error) {
          logger.error(`Received response message without id: Error is: 
${JSON.stringify(responseMessage.error, undefined, 4)}`);
        } else {
          logger.error(`Received response message without id. No further error information provided.`);
        }
      } else {
        const key = responseMessage.id;
        const responsePromise = responsePromises.get(key);
        traceReceivedResponse(responseMessage, responsePromise);
        if (responsePromise !== undefined) {
          responsePromises.delete(key);
          try {
            if (responseMessage.error) {
              const error = responseMessage.error;
              responsePromise.reject(new messages_1.ResponseError(error.code, error.message, error.data));
            } else if (responseMessage.result !== undefined) {
              responsePromise.resolve(responseMessage.result);
            } else {
              throw new Error("Should never happen.");
            }
          } catch (error) {
            if (error.message) {
              logger.error(`Response handler '${responsePromise.method}' failed with message: ${error.message}`);
            } else {
              logger.error(`Response handler '${responsePromise.method}' failed unexpectedly.`);
            }
          }
        }
      }
    }
    async function handleNotification(message) {
      if (isDisposed()) {
        return;
      }
      let type = undefined;
      let notificationHandler;
      if (message.method === CancelNotification.type.method) {
        const cancelId = message.params.id;
        knownCanceledRequests.delete(cancelId);
        traceReceivedNotification(message);
        return;
      } else {
        const element = notificationHandlers.get(message.method);
        if (element) {
          notificationHandler = element.handler;
          type = element.type;
        }
      }
      if (notificationHandler || starNotificationHandler) {
        try {
          traceReceivedNotification(message);
          if (notificationHandler) {
            if (message.params === undefined) {
              if (type !== undefined) {
                if (type.numberOfParams !== 0 && type.parameterStructures !== messages_1.ParameterStructures.byName) {
                  logger.error(`Notification ${message.method} defines ${type.numberOfParams} params but received none.`);
                }
              }
              await notificationHandler();
            } else if (Array.isArray(message.params)) {
              const params = message.params;
              if (message.method === ProgressNotification.type.method && params.length === 2 && ProgressToken.is(params[0])) {
                await notificationHandler({ token: params[0], value: params[1] });
              } else {
                if (type !== undefined) {
                  if (type.parameterStructures === messages_1.ParameterStructures.byName) {
                    logger.error(`Notification ${message.method} defines parameters by name but received parameters by position`);
                  }
                  if (type.numberOfParams !== message.params.length) {
                    logger.error(`Notification ${message.method} defines ${type.numberOfParams} params but received ${params.length} arguments`);
                  }
                }
                await notificationHandler(...params);
              }
            } else {
              if (type !== undefined && type.parameterStructures === messages_1.ParameterStructures.byPosition) {
                logger.error(`Notification ${message.method} defines parameters by position but received parameters by name`);
              }
              await notificationHandler(message.params);
            }
          } else if (starNotificationHandler) {
            await starNotificationHandler(message.method, message.params);
          }
        } catch (error) {
          if (error.message) {
            logger.error(`Notification handler '${message.method}' failed with message: ${error.message}`);
          } else {
            logger.error(`Notification handler '${message.method}' failed unexpectedly.`);
          }
        }
      } else {
        unhandledNotificationEmitter.fire(message);
      }
    }
    function handleInvalidMessage(message) {
      if (!message) {
        logger.error("Received empty message.");
        return;
      }
      logger.error(`Received message which is neither a response nor a notification message:
${JSON.stringify(message, null, 4)}`);
      const responseMessage = message;
      if (Is.string(responseMessage.id) || Is.number(responseMessage.id)) {
        const key = responseMessage.id;
        const responseHandler = responsePromises.get(key);
        if (responseHandler) {
          responseHandler.reject(new Error("The received response has neither a result nor an error property."));
        }
      }
    }
    function stringifyTrace(params) {
      if (params === undefined || params === null) {
        return;
      }
      switch (trace) {
        case Trace.Verbose:
          return JSON.stringify(params, null, 4);
        case Trace.Compact:
          return JSON.stringify(params);
        default:
          return;
      }
    }
    function traceSendingRequest(message) {
      if (trace === Trace.Off || !tracer) {
        return;
      }
      if (traceFormat === TraceFormat.Text) {
        let data = undefined;
        if ((trace === Trace.Verbose || trace === Trace.Compact) && message.params) {
          data = `Params: ${stringifyTrace(message.params)}`;
        }
        tracer.log(`Sending request '${message.method} - (${message.id})'.`, data);
      } else {
        logLSPMessage("send-request", message);
      }
    }
    function traceSendingNotification(message) {
      if (trace === Trace.Off || !tracer) {
        return;
      }
      if (traceFormat === TraceFormat.Text) {
        let data = undefined;
        if (trace === Trace.Verbose || trace === Trace.Compact) {
          if (message.params) {
            data = `Params: ${stringifyTrace(message.params)}`;
          } else {
            data = "No parameters provided.";
          }
        }
        tracer.log(`Sending notification '${message.method}'.`, data);
      } else {
        logLSPMessage("send-notification", message);
      }
    }
    function traceSendingResponse(message, method, startTime) {
      if (trace === Trace.Off || !tracer) {
        return;
      }
      if (traceFormat === TraceFormat.Text) {
        let data = undefined;
        if (trace === Trace.Verbose || trace === Trace.Compact) {
          if (message.error && message.error.data) {
            data = `Error data: ${stringifyTrace(message.error.data)}`;
          } else {
            if (message.result) {
              data = `Result: ${stringifyTrace(message.result)}`;
            } else if (message.error === undefined) {
              data = "No result returned.";
            }
          }
        }
        const error = message.error ? ` Request failed: ${message.error.message} (${message.error.code}).` : "";
        tracer.log(`Sending response '${method} - (${message.id})'. Processing request took ${Date.now() - startTime}ms.${error}`, data);
      } else {
        logLSPMessage("send-response", message);
      }
    }
    function traceReceivedRequest(message) {
      if (trace === Trace.Off || !tracer) {
        return;
      }
      if (traceFormat === TraceFormat.Text) {
        let data = undefined;
        if ((trace === Trace.Verbose || trace === Trace.Compact) && message.params) {
          data = `Params: ${stringifyTrace(message.params)}`;
        }
        tracer.log(`Received request '${message.method} - (${message.id})'.`, data);
      } else {
        logLSPMessage("receive-request", message);
      }
    }
    function traceReceivedNotification(message) {
      if (trace === Trace.Off || !tracer || message.method === LogTraceNotification.type.method) {
        return;
      }
      if (traceFormat === TraceFormat.Text) {
        let data = undefined;
        if (trace === Trace.Verbose || trace === Trace.Compact) {
          if (message.params) {
            data = `Params: ${stringifyTrace(message.params)}`;
          } else {
            data = "No parameters provided.";
          }
        }
        tracer.log(`Received notification '${message.method}'.`, data);
      } else {
        logLSPMessage("receive-notification", message);
      }
    }
    function traceReceivedResponse(message, responsePromise) {
      if (trace === Trace.Off || !tracer) {
        return;
      }
      if (traceFormat === TraceFormat.Text) {
        let data = undefined;
        if (trace === Trace.Verbose || trace === Trace.Compact) {
          if (message.error && message.error.data) {
            data = `Error data: ${stringifyTrace(message.error.data)}`;
          } else {
            if (message.result) {
              data = `Result: ${stringifyTrace(message.result)}`;
            } else if (message.error === undefined) {
              data = "No result returned.";
            }
          }
        }
        if (responsePromise) {
          const error = message.error ? ` Request failed: ${message.error.message} (${message.error.code}).` : "";
          tracer.log(`Received response '${responsePromise.method} - (${message.id})' in ${Date.now() - responsePromise.timerStart}ms.${error}`, data);
        } else {
          tracer.log(`Received response ${message.id} without active response promise.`, data);
        }
      } else {
        logLSPMessage("receive-response", message);
      }
    }
    function logLSPMessage(type, message) {
      if (!tracer || trace === Trace.Off) {
        return;
      }
      const lspMessage = {
        isLSPMessage: true,
        type,
        message,
        timestamp: Date.now()
      };
      tracer.log(lspMessage);
    }
    function throwIfClosedOrDisposed() {
      if (isClosed()) {
        throw new ConnectionError(ConnectionErrors.Closed, "Connection is closed.");
      }
      if (isDisposed()) {
        throw new ConnectionError(ConnectionErrors.Disposed, "Connection is disposed.");
      }
    }
    function throwIfListening() {
      if (isListening()) {
        throw new ConnectionError(ConnectionErrors.AlreadyListening, "Connection is already listening");
      }
    }
    function throwIfNotListening() {
      if (!isListening()) {
        throw new Error("Call listen() first.");
      }
    }
    function undefinedToNull(param) {
      if (param === undefined) {
        return null;
      } else {
        return param;
      }
    }
    function nullToUndefined(param) {
      if (param === null) {
        return;
      } else {
        return param;
      }
    }
    function isNamedParam(param) {
      return param !== undefined && param !== null && !Array.isArray(param) && typeof param === "object";
    }
    function computeSingleParam(parameterStructures, param) {
      switch (parameterStructures) {
        case messages_1.ParameterStructures.auto:
          if (isNamedParam(param)) {
            return nullToUndefined(param);
          } else {
            return [undefinedToNull(param)];
          }
        case messages_1.ParameterStructures.byName:
          if (!isNamedParam(param)) {
            throw new Error(`Received parameters by name but param is not an object literal.`);
          }
          return nullToUndefined(param);
        case messages_1.ParameterStructures.byPosition:
          return [undefinedToNull(param)];
        default:
          throw new Error(`Unknown parameter structure ${parameterStructures.toString()}`);
      }
    }
    function computeMessageParams(type, params) {
      let result;
      const numberOfParams = type.numberOfParams;
      switch (numberOfParams) {
        case 0:
          result = undefined;
          break;
        case 1:
          result = computeSingleParam(type.parameterStructures, params[0]);
          break;
        default:
          result = [];
          for (let i = 0;i < params.length && i < numberOfParams; i++) {
            result.push(undefinedToNull(params[i]));
          }
          if (params.length < numberOfParams) {
            for (let i = params.length;i < numberOfParams; i++) {
              result.push(null);
            }
          }
          break;
      }
      return result;
    }
    const connection = {
      sendNotification: (type, ...args) => {
        throwIfClosedOrDisposed();
        let method;
        let messageParams;
        if (Is.string(type)) {
          method = type;
          const first = args[0];
          let paramStart = 0;
          let parameterStructures = messages_1.ParameterStructures.auto;
          if (messages_1.ParameterStructures.is(first)) {
            paramStart = 1;
            parameterStructures = first;
          }
          const paramEnd = args.length;
          const numberOfParams = paramEnd - paramStart;
          switch (numberOfParams) {
            case 0:
              messageParams = undefined;
              break;
            case 1:
              messageParams = computeSingleParam(parameterStructures, args[paramStart]);
              break;
            default:
              if (parameterStructures === messages_1.ParameterStructures.byName) {
                throw new Error(`Received ${numberOfParams} parameters for 'by Name' notification parameter structure.`);
              }
              messageParams = args.slice(paramStart, paramEnd).map((value) => undefinedToNull(value));
              break;
          }
        } else {
          const params = args;
          method = type.method;
          messageParams = computeMessageParams(type, params);
        }
        const notificationMessage = {
          jsonrpc: version,
          method,
          params: messageParams
        };
        traceSendingNotification(notificationMessage);
        return messageWriter.write(notificationMessage).catch((error) => {
          logger.error(`Sending notification failed.`);
          throw error;
        });
      },
      onNotification: (type, handler) => {
        throwIfClosedOrDisposed();
        let method;
        if (Is.func(type)) {
          starNotificationHandler = type;
        } else if (handler) {
          if (Is.string(type)) {
            method = type;
            notificationHandlers.set(type, { type: undefined, handler });
          } else {
            method = type.method;
            notificationHandlers.set(type.method, { type, handler });
          }
        }
        return {
          dispose: () => {
            if (method !== undefined) {
              if (notificationHandlers.get(method)?.handler === handler) {
                notificationHandlers.delete(method);
              }
            } else if (starNotificationHandler === type) {
              starNotificationHandler = undefined;
            }
          }
        };
      },
      onProgress: (_type, token, handler) => {
        if (progressHandlers.has(token)) {
          throw new Error(`Progress handler for token ${token} already registered`);
        }
        progressHandlers.set(token, handler);
        return {
          dispose: () => {
            if (progressHandlers.get(token) === handler) {
              progressHandlers.delete(token);
            }
          }
        };
      },
      sendProgress: (_type, token, value) => {
        return connection.sendNotification(ProgressNotification.type, { token, value });
      },
      onUnhandledProgress: unhandledProgressEmitter.event,
      sendRequest: (type, ...args) => {
        throwIfClosedOrDisposed();
        throwIfNotListening();
        function sendCancellation(connection, id) {
          const p = cancellationStrategy.sender.sendCancellation(connection, id);
          if (p === undefined) {
            logger.log(`Received no promise from cancellation strategy when cancelling id ${id}`);
          } else {
            p.catch(() => {
              logger.log(`Sending cancellation messages for id ${id} failed.`);
            });
          }
        }
        let method;
        let messageParams;
        let token = undefined;
        if (Is.string(type)) {
          method = type;
          const first = args[0];
          const last = args[args.length - 1];
          let paramStart = 0;
          let parameterStructures = messages_1.ParameterStructures.auto;
          if (messages_1.ParameterStructures.is(first)) {
            paramStart = 1;
            parameterStructures = first;
          }
          let paramEnd = args.length;
          if (cancellation_1.CancellationToken.is(last)) {
            paramEnd = paramEnd - 1;
            token = last;
          }
          const numberOfParams = paramEnd - paramStart;
          switch (numberOfParams) {
            case 0:
              messageParams = undefined;
              break;
            case 1:
              messageParams = computeSingleParam(parameterStructures, args[paramStart]);
              break;
            default:
              if (parameterStructures === messages_1.ParameterStructures.byName) {
                throw new Error(`Received ${numberOfParams} parameters for 'by Name' request parameter structure.`);
              }
              messageParams = args.slice(paramStart, paramEnd).map((value) => undefinedToNull(value));
              break;
          }
        } else {
          const params = args;
          method = type.method;
          messageParams = computeMessageParams(type, params);
          const numberOfParams = type.numberOfParams;
          token = cancellation_1.CancellationToken.is(params[numberOfParams]) ? params[numberOfParams] : undefined;
        }
        const id = sequenceNumber++;
        let disposable;
        let tokenWasCancelled = false;
        if (token !== undefined) {
          if (token.isCancellationRequested) {
            tokenWasCancelled = true;
          } else {
            disposable = token.onCancellationRequested(() => {
              sendCancellation(connection, id);
            });
          }
        }
        const requestMessage = {
          jsonrpc: version,
          id,
          method,
          params: messageParams
        };
        traceSendingRequest(requestMessage);
        if (typeof cancellationStrategy.sender.enableCancellation === "function") {
          cancellationStrategy.sender.enableCancellation(requestMessage);
        }
        return new Promise(async (resolve, reject) => {
          const resolveWithCleanup = (r) => {
            resolve(r);
            cancellationStrategy.sender.cleanup(id);
            disposable?.dispose();
          };
          const rejectWithCleanup = (r) => {
            reject(r);
            cancellationStrategy.sender.cleanup(id);
            disposable?.dispose();
          };
          const responsePromise = { method, timerStart: Date.now(), resolve: resolveWithCleanup, reject: rejectWithCleanup };
          try {
            responsePromises.set(id, responsePromise);
            await messageWriter.write(requestMessage);
            if (tokenWasCancelled) {
              sendCancellation(connection, id);
            }
          } catch (error) {
            responsePromises.delete(id);
            responsePromise.reject(new messages_1.ResponseError(messages_1.ErrorCodes.MessageWriteError, error.message ? error.message : "Unknown reason"));
            logger.error(`Sending request failed.`);
          }
        });
      },
      onRequest: (type, handler) => {
        throwIfClosedOrDisposed();
        let method = null;
        if (StarRequestHandler.is(type)) {
          method = undefined;
          starRequestHandler = type;
        } else if (Is.string(type)) {
          method = null;
          if (handler !== undefined) {
            method = type;
            requestHandlers.set(type, { handler, type: undefined });
          }
        } else {
          if (handler !== undefined) {
            method = type.method;
            requestHandlers.set(type.method, { type, handler });
          }
        }
        return {
          dispose: () => {
            if (method === null) {
              return;
            }
            if (method !== undefined) {
              if (requestHandlers.get(method)?.handler === handler) {
                requestHandlers.delete(method);
              }
            } else if (starRequestHandler === type) {
              starRequestHandler = undefined;
            }
          }
        };
      },
      hasPendingResponse: () => {
        return responsePromises.size > 0;
      },
      trace: async (_value, _tracer, sendNotificationOrTraceOptions) => {
        let _sendNotification = false;
        let _traceFormat = TraceFormat.Text;
        if (sendNotificationOrTraceOptions !== undefined) {
          if (Is.boolean(sendNotificationOrTraceOptions)) {
            _sendNotification = sendNotificationOrTraceOptions;
          } else {
            _sendNotification = sendNotificationOrTraceOptions.sendNotification || false;
            _traceFormat = sendNotificationOrTraceOptions.traceFormat || TraceFormat.Text;
          }
        }
        trace = _value;
        traceFormat = _traceFormat;
        if (trace === Trace.Off) {
          tracer = undefined;
        } else {
          tracer = _tracer;
        }
        if (_sendNotification && !isClosed() && !isDisposed()) {
          await connection.sendNotification(SetTraceNotification.type, { value: Trace.toString(_value) });
        }
      },
      onError: errorEmitter.event,
      onClose: closeEmitter.event,
      onUnhandledNotification: unhandledNotificationEmitter.event,
      onDispose: disposeEmitter.event,
      end: () => {
        messageWriter.end();
      },
      dispose: () => {
        if (isDisposed()) {
          return;
        }
        state = ConnectionState.Disposed;
        disposeEmitter.fire(undefined);
        const error = new messages_1.ResponseError(messages_1.ErrorCodes.PendingResponseRejected, "Pending response rejected since connection got disposed");
        for (const promise of responsePromises.values()) {
          promise.reject(error);
        }
        responsePromises = new Map;
        requestTokens = new Map;
        knownCanceledRequests = new Set;
        messageQueue = new linkedMap_1.LinkedMap;
        if (Is.func(messageWriter.dispose)) {
          messageWriter.dispose();
        }
        if (Is.func(messageReader.dispose)) {
          messageReader.dispose();
        }
      },
      listen: () => {
        throwIfClosedOrDisposed();
        throwIfListening();
        state = ConnectionState.Listening;
        messageReader.listen(callback);
      },
      inspect: () => {
        (0, ral_1.default)().console.log("inspect");
      }
    };
    connection.onNotification(LogTraceNotification.type, (params) => {
      if (trace === Trace.Off || !tracer) {
        return;
      }
      const verbose = trace === Trace.Verbose || trace === Trace.Compact;
      tracer.log(params.message, verbose ? params.verbose : undefined);
    });
    connection.onNotification(ProgressNotification.type, async (params) => {
      const handler = progressHandlers.get(params.token);
      if (handler) {
        await handler(params.value);
      } else {
        unhandledProgressEmitter.fire(params);
      }
    });
    return connection;
  }
});

// node_modules/.bun/vscode-jsonrpc@10.0.2/node_modules/vscode-jsonrpc/lib/common/api.js
var require_api = __commonJS(function(exports) {
  var __importDefault = exports && exports.__importDefault || function(mod) {
    return mod && mod.__esModule ? mod : { default: mod };
  };
  Object.defineProperty(exports, "__esModule", { value: true });
  exports.ProgressType = exports.ProgressToken = exports.createMessageConnection = exports.NullLogger = exports.ConnectionOptions = exports.ConnectionStrategy = exports.AbstractMessageBuffer = exports.WriteableStreamMessageWriter = exports.AbstractMessageWriter = exports.MessageWriter = exports.ReadableStreamMessageReader = exports.AbstractMessageReader = exports.MessageReader = exports.SharedArrayReceiverStrategy = exports.SharedArraySenderStrategy = exports.CancellationToken = exports.CancellationTokenSource = exports.Emitter = exports.Event = exports.Disposable = exports.LRUCache = exports.Touch = exports.LinkedMap = exports.ParameterStructures = exports.NotificationType9 = exports.NotificationType8 = exports.NotificationType7 = exports.NotificationType6 = exports.NotificationType5 = exports.NotificationType4 = exports.NotificationType3 = exports.NotificationType2 = exports.NotificationType1 = exports.NotificationType0 = exports.NotificationType = exports.ErrorCodes = exports.ResponseError = exports.RequestType9 = exports.RequestType8 = exports.RequestType7 = exports.RequestType6 = exports.RequestType5 = exports.RequestType4 = exports.RequestType3 = exports.RequestType2 = exports.RequestType1 = exports.RequestType0 = exports.RequestType = exports.Message = exports.RAL = undefined;
  exports.MessageStrategy = exports.CancellationStrategy = exports.CancellationSenderStrategy = exports.RequestCancellationReceiverStrategy = exports.IdCancellationReceiverStrategy = exports.CancellationReceiverStrategy = exports.ConnectionError = exports.ConnectionErrors = exports.LogTraceNotification = exports.SetTraceNotification = exports.TraceFormat = exports.TraceValues = exports.TraceValue = exports.Trace = undefined;
  var messages_1 = require_messages();
  Object.defineProperty(exports, "Message", { enumerable: true, get: function() {
    return messages_1.Message;
  } });
  Object.defineProperty(exports, "RequestType", { enumerable: true, get: function() {
    return messages_1.RequestType;
  } });
  Object.defineProperty(exports, "RequestType0", { enumerable: true, get: function() {
    return messages_1.RequestType0;
  } });
  Object.defineProperty(exports, "RequestType1", { enumerable: true, get: function() {
    return messages_1.RequestType1;
  } });
  Object.defineProperty(exports, "RequestType2", { enumerable: true, get: function() {
    return messages_1.RequestType2;
  } });
  Object.defineProperty(exports, "RequestType3", { enumerable: true, get: function() {
    return messages_1.RequestType3;
  } });
  Object.defineProperty(exports, "RequestType4", { enumerable: true, get: function() {
    return messages_1.RequestType4;
  } });
  Object.defineProperty(exports, "RequestType5", { enumerable: true, get: function() {
    return messages_1.RequestType5;
  } });
  Object.defineProperty(exports, "RequestType6", { enumerable: true, get: function() {
    return messages_1.RequestType6;
  } });
  Object.defineProperty(exports, "RequestType7", { enumerable: true, get: function() {
    return messages_1.RequestType7;
  } });
  Object.defineProperty(exports, "RequestType8", { enumerable: true, get: function() {
    return messages_1.RequestType8;
  } });
  Object.defineProperty(exports, "RequestType9", { enumerable: true, get: function() {
    return messages_1.RequestType9;
  } });
  Object.defineProperty(exports, "ResponseError", { enumerable: true, get: function() {
    return messages_1.ResponseError;
  } });
  Object.defineProperty(exports, "ErrorCodes", { enumerable: true, get: function() {
    return messages_1.ErrorCodes;
  } });
  Object.defineProperty(exports, "NotificationType", { enumerable: true, get: function() {
    return messages_1.NotificationType;
  } });
  Object.defineProperty(exports, "NotificationType0", { enumerable: true, get: function() {
    return messages_1.NotificationType0;
  } });
  Object.defineProperty(exports, "NotificationType1", { enumerable: true, get: function() {
    return messages_1.NotificationType1;
  } });
  Object.defineProperty(exports, "NotificationType2", { enumerable: true, get: function() {
    return messages_1.NotificationType2;
  } });
  Object.defineProperty(exports, "NotificationType3", { enumerable: true, get: function() {
    return messages_1.NotificationType3;
  } });
  Object.defineProperty(exports, "NotificationType4", { enumerable: true, get: function() {
    return messages_1.NotificationType4;
  } });
  Object.defineProperty(exports, "NotificationType5", { enumerable: true, get: function() {
    return messages_1.NotificationType5;
  } });
  Object.defineProperty(exports, "NotificationType6", { enumerable: true, get: function() {
    return messages_1.NotificationType6;
  } });
  Object.defineProperty(exports, "NotificationType7", { enumerable: true, get: function() {
    return messages_1.NotificationType7;
  } });
  Object.defineProperty(exports, "NotificationType8", { enumerable: true, get: function() {
    return messages_1.NotificationType8;
  } });
  Object.defineProperty(exports, "NotificationType9", { enumerable: true, get: function() {
    return messages_1.NotificationType9;
  } });
  Object.defineProperty(exports, "ParameterStructures", { enumerable: true, get: function() {
    return messages_1.ParameterStructures;
  } });
  var linkedMap_1 = require_linkedMap();
  Object.defineProperty(exports, "LinkedMap", { enumerable: true, get: function() {
    return linkedMap_1.LinkedMap;
  } });
  Object.defineProperty(exports, "LRUCache", { enumerable: true, get: function() {
    return linkedMap_1.LRUCache;
  } });
  Object.defineProperty(exports, "Touch", { enumerable: true, get: function() {
    return linkedMap_1.Touch;
  } });
  var disposable_1 = require_disposable();
  Object.defineProperty(exports, "Disposable", { enumerable: true, get: function() {
    return disposable_1.Disposable;
  } });
  var events_1 = require_events();
  Object.defineProperty(exports, "Event", { enumerable: true, get: function() {
    return events_1.Event;
  } });
  Object.defineProperty(exports, "Emitter", { enumerable: true, get: function() {
    return events_1.Emitter;
  } });
  var cancellation_1 = require_cancellation();
  Object.defineProperty(exports, "CancellationTokenSource", { enumerable: true, get: function() {
    return cancellation_1.CancellationTokenSource;
  } });
  Object.defineProperty(exports, "CancellationToken", { enumerable: true, get: function() {
    return cancellation_1.CancellationToken;
  } });
  var sharedArrayCancellation_1 = require_sharedArrayCancellation();
  Object.defineProperty(exports, "SharedArraySenderStrategy", { enumerable: true, get: function() {
    return sharedArrayCancellation_1.SharedArraySenderStrategy;
  } });
  Object.defineProperty(exports, "SharedArrayReceiverStrategy", { enumerable: true, get: function() {
    return sharedArrayCancellation_1.SharedArrayReceiverStrategy;
  } });
  var messageReader_1 = require_messageReader();
  Object.defineProperty(exports, "MessageReader", { enumerable: true, get: function() {
    return messageReader_1.MessageReader;
  } });
  Object.defineProperty(exports, "AbstractMessageReader", { enumerable: true, get: function() {
    return messageReader_1.AbstractMessageReader;
  } });
  Object.defineProperty(exports, "ReadableStreamMessageReader", { enumerable: true, get: function() {
    return messageReader_1.ReadableStreamMessageReader;
  } });
  var messageWriter_1 = require_messageWriter();
  Object.defineProperty(exports, "MessageWriter", { enumerable: true, get: function() {
    return messageWriter_1.MessageWriter;
  } });
  Object.defineProperty(exports, "AbstractMessageWriter", { enumerable: true, get: function() {
    return messageWriter_1.AbstractMessageWriter;
  } });
  Object.defineProperty(exports, "WriteableStreamMessageWriter", { enumerable: true, get: function() {
    return messageWriter_1.WriteableStreamMessageWriter;
  } });
  var messageBuffer_1 = require_messageBuffer();
  Object.defineProperty(exports, "AbstractMessageBuffer", { enumerable: true, get: function() {
    return messageBuffer_1.AbstractMessageBuffer;
  } });
  var connection_1 = require_connection();
  Object.defineProperty(exports, "ConnectionStrategy", { enumerable: true, get: function() {
    return connection_1.ConnectionStrategy;
  } });
  Object.defineProperty(exports, "ConnectionOptions", { enumerable: true, get: function() {
    return connection_1.ConnectionOptions;
  } });
  Object.defineProperty(exports, "NullLogger", { enumerable: true, get: function() {
    return connection_1.NullLogger;
  } });
  Object.defineProperty(exports, "createMessageConnection", { enumerable: true, get: function() {
    return connection_1.createMessageConnection;
  } });
  Object.defineProperty(exports, "ProgressToken", { enumerable: true, get: function() {
    return connection_1.ProgressToken;
  } });
  Object.defineProperty(exports, "ProgressType", { enumerable: true, get: function() {
    return connection_1.ProgressType;
  } });
  Object.defineProperty(exports, "Trace", { enumerable: true, get: function() {
    return connection_1.Trace;
  } });
  Object.defineProperty(exports, "TraceValue", { enumerable: true, get: function() {
    return connection_1.TraceValue;
  } });
  Object.defineProperty(exports, "TraceFormat", { enumerable: true, get: function() {
    return connection_1.TraceFormat;
  } });
  Object.defineProperty(exports, "SetTraceNotification", { enumerable: true, get: function() {
    return connection_1.SetTraceNotification;
  } });
  Object.defineProperty(exports, "LogTraceNotification", { enumerable: true, get: function() {
    return connection_1.LogTraceNotification;
  } });
  Object.defineProperty(exports, "ConnectionErrors", { enumerable: true, get: function() {
    return connection_1.ConnectionErrors;
  } });
  Object.defineProperty(exports, "ConnectionError", { enumerable: true, get: function() {
    return connection_1.ConnectionError;
  } });
  Object.defineProperty(exports, "CancellationReceiverStrategy", { enumerable: true, get: function() {
    return connection_1.CancellationReceiverStrategy;
  } });
  Object.defineProperty(exports, "IdCancellationReceiverStrategy", { enumerable: true, get: function() {
    return connection_1.IdCancellationReceiverStrategy;
  } });
  Object.defineProperty(exports, "RequestCancellationReceiverStrategy", { enumerable: true, get: function() {
    return connection_1.RequestCancellationReceiverStrategy;
  } });
  Object.defineProperty(exports, "CancellationSenderStrategy", { enumerable: true, get: function() {
    return connection_1.CancellationSenderStrategy;
  } });
  Object.defineProperty(exports, "CancellationStrategy", { enumerable: true, get: function() {
    return connection_1.CancellationStrategy;
  } });
  Object.defineProperty(exports, "MessageStrategy", { enumerable: true, get: function() {
    return connection_1.MessageStrategy;
  } });
  Object.defineProperty(exports, "TraceValues", { enumerable: true, get: function() {
    return connection_1.TraceValues;
  } });
  var ral_1 = __importDefault(require_ral());
  exports.RAL = ral_1.default;
});

// node_modules/.bun/vscode-jsonrpc@10.0.2/node_modules/vscode-jsonrpc/lib/node/ril.js
var require_ril = __commonJS(function(exports) {
  Object.defineProperty(exports, "__esModule", { value: true });
  var util_1 = __require("util");
  var crypto_1 = __require("crypto");
  var api_1 = require_api();

  class MessageBuffer extends api_1.AbstractMessageBuffer {
    static emptyBuffer = Buffer.allocUnsafe(0);
    constructor(encoding = "utf-8") {
      super(encoding);
    }
    emptyBuffer() {
      return MessageBuffer.emptyBuffer;
    }
    fromString(value, encoding) {
      return Buffer.from(value, encoding);
    }
    toString(value, encoding) {
      if (value instanceof Buffer) {
        return value.toString(encoding);
      } else {
        return new util_1.TextDecoder(encoding).decode(value);
      }
    }
    asNative(buffer, length) {
      if (length === undefined) {
        return buffer instanceof Buffer ? buffer : Buffer.from(buffer);
      } else {
        return buffer instanceof Buffer ? buffer.slice(0, length) : Buffer.from(buffer.subarray(0, length));
      }
    }
    allocNative(length) {
      return Buffer.allocUnsafe(length);
    }
  }

  class ReadableStreamWrapper {
    stream;
    constructor(stream) {
      this.stream = stream;
    }
    onClose(listener) {
      this.stream.on("close", listener);
      return api_1.Disposable.create(() => this.stream.off("close", listener));
    }
    onError(listener) {
      this.stream.on("error", listener);
      return api_1.Disposable.create(() => this.stream.off("error", listener));
    }
    onEnd(listener) {
      this.stream.on("end", listener);
      return api_1.Disposable.create(() => this.stream.off("end", listener));
    }
    onData(listener) {
      this.stream.on("data", listener);
      return api_1.Disposable.create(() => this.stream.off("data", listener));
    }
  }

  class WritableStreamWrapper {
    stream;
    constructor(stream) {
      this.stream = stream;
    }
    onClose(listener) {
      this.stream.on("close", listener);
      return api_1.Disposable.create(() => this.stream.off("close", listener));
    }
    onError(listener) {
      this.stream.on("error", listener);
      return api_1.Disposable.create(() => this.stream.off("error", listener));
    }
    onEnd(listener) {
      this.stream.on("end", listener);
      return api_1.Disposable.create(() => this.stream.off("end", listener));
    }
    write(data, encoding) {
      return new Promise((resolve, reject) => {
        const callback = (error) => {
          if (error === undefined || error === null) {
            resolve();
          } else {
            reject(error);
          }
        };
        if (typeof data === "string") {
          this.stream.write(data, encoding, callback);
        } else {
          this.stream.write(data, callback);
        }
      });
    }
    end() {
      this.stream.end();
    }
  }
  var _ril = Object.freeze({
    crypto: Object.freeze({
      randomUUID: () => (0, crypto_1.randomUUID)()
    }),
    messageBuffer: Object.freeze({
      create: (encoding) => new MessageBuffer(encoding)
    }),
    applicationJson: Object.freeze({
      encoder: Object.freeze({
        name: "application/json",
        encode: (msg, options) => {
          try {
            return Promise.resolve(Buffer.from(JSON.stringify(msg, undefined, 0), options.charset));
          } catch (err) {
            return Promise.reject(err);
          }
        }
      }),
      decoder: Object.freeze({
        name: "application/json",
        decode: (buffer, options) => {
          try {
            if (buffer instanceof Buffer) {
              return Promise.resolve(JSON.parse(buffer.toString(options.charset)));
            } else {
              return Promise.resolve(JSON.parse(new util_1.TextDecoder(options.charset).decode(buffer)));
            }
          } catch (err) {
            return Promise.reject(err);
          }
        }
      })
    }),
    stream: Object.freeze({
      asReadableStream: (stream) => new ReadableStreamWrapper(stream),
      asWritableStream: (stream) => new WritableStreamWrapper(stream)
    }),
    console,
    timer: Object.freeze({
      setTimeout(callback, ms, ...args) {
        const handle = setTimeout(callback, ms, ...args);
        return { dispose: () => clearTimeout(handle) };
      },
      setImmediate(callback, ...args) {
        const handle = setImmediate(callback, ...args);
        return { dispose: () => clearImmediate(handle) };
      },
      setInterval(callback, ms, ...args) {
        const handle = setInterval(callback, ms, ...args);
        return { dispose: () => clearInterval(handle) };
      }
    })
  });
  function RIL() {
    return _ril;
  }
  (function(RIL) {
    function install() {
      api_1.RAL.install(_ril);
    }
    RIL.install = install;
  })(RIL || (RIL = {}));
  exports.default = RIL;
});

// node_modules/.bun/vscode-jsonrpc@10.0.2/node_modules/vscode-jsonrpc/lib/node/main.js
var require_main = __commonJS(function(exports) {
  var __createBinding = exports && exports.__createBinding || (Object.create ? function(o, m, k, k2) {
    if (k2 === undefined)
      k2 = k;
    var desc = Object.getOwnPropertyDescriptor(m, k);
    if (!desc || ("get" in desc ? !m.__esModule : desc.writable || desc.configurable)) {
      desc = { enumerable: true, get: function() {
        return m[k];
      } };
    }
    Object.defineProperty(o, k2, desc);
  } : function(o, m, k, k2) {
    if (k2 === undefined)
      k2 = k;
    o[k2] = m[k];
  });
  var __setModuleDefault = exports && exports.__setModuleDefault || (Object.create ? function(o, v) {
    Object.defineProperty(o, "default", { enumerable: true, value: v });
  } : function(o, v) {
    o["default"] = v;
  });
  var __importStar = exports && exports.__importStar || function() {
    var ownKeys = function(o) {
      ownKeys = Object.getOwnPropertyNames || function(o) {
        var ar = [];
        for (var k in o)
          if (Object.prototype.hasOwnProperty.call(o, k))
            ar[ar.length] = k;
        return ar;
      };
      return ownKeys(o);
    };
    return function(mod) {
      if (mod && mod.__esModule)
        return mod;
      var result = {};
      if (mod != null) {
        for (var k = ownKeys(mod), i = 0;i < k.length; i++)
          if (k[i] !== "default")
            __createBinding(result, mod, k[i]);
      }
      __setModuleDefault(result, mod);
      return result;
    };
  }();
  var __exportStar = exports && exports.__exportStar || function(m, exports2) {
    for (var p in m)
      if (p !== "default" && !Object.prototype.hasOwnProperty.call(exports2, p))
        __createBinding(exports2, m, p);
  };
  var __importDefault = exports && exports.__importDefault || function(mod) {
    return mod && mod.__esModule ? mod : { default: mod };
  };
  Object.defineProperty(exports, "__esModule", { value: true });
  exports.StreamMessageWriter = exports.StreamMessageReader = exports.SocketMessageWriter = exports.SocketMessageReader = exports.PortMessageWriter = exports.PortMessageReader = exports.IPCMessageWriter = exports.IPCMessageReader = undefined;
  exports.generateRandomPipeName = generateRandomPipeName;
  exports.createClientPipeTransport = createClientPipeTransport;
  exports.createServerPipeTransport = createServerPipeTransport;
  exports.createClientSocketTransport = createClientSocketTransport;
  exports.createServerSocketTransport = createServerSocketTransport;
  exports.createMessageConnection = createMessageConnection;
  var ril_1 = __importDefault(require_ril());
  ril_1.default.install();
  var path = __importStar(__require("path"));
  var os = __importStar(__require("os"));
  var fs = __importStar(__require("fs"));
  var crypto_1 = __require("crypto");
  var net_1 = __require("net");
  var api_1 = require_api();
  __exportStar(require_api(), exports);

  class IPCMessageReader extends api_1.AbstractMessageReader {
    process;
    constructor(process2) {
      super();
      this.process = process2;
      const eventEmitter = this.process;
      eventEmitter.on("error", (error) => this.fireError(error));
      eventEmitter.on("close", () => this.fireClose());
    }
    listen(callback) {
      this.process.on("message", callback);
      return api_1.Disposable.create(() => this.process.off("message", callback));
    }
  }
  exports.IPCMessageReader = IPCMessageReader;

  class IPCMessageWriter extends api_1.AbstractMessageWriter {
    process;
    errorCount;
    constructor(process2) {
      super();
      this.process = process2;
      this.errorCount = 0;
      const eventEmitter = this.process;
      eventEmitter.on("error", (error) => this.fireError(error));
      eventEmitter.on("close", () => this.fireClose());
    }
    write(msg) {
      try {
        if (typeof this.process.send === "function") {
          this.process.send(msg, undefined, undefined, (error) => {
            if (error) {
              this.errorCount++;
              this.handleError(error, msg);
            } else {
              this.errorCount = 0;
            }
          });
        }
        return Promise.resolve();
      } catch (error) {
        this.handleError(error, msg);
        return Promise.reject(error);
      }
    }
    handleError(error, msg) {
      this.errorCount++;
      this.fireError(error, msg, this.errorCount);
    }
    end() {}
  }
  exports.IPCMessageWriter = IPCMessageWriter;

  class PortMessageReader extends api_1.AbstractMessageReader {
    onData;
    constructor(port) {
      super();
      this.onData = new api_1.Emitter;
      port.on("close", () => this.fireClose());
      port.on("error", (error) => this.fireError(error));
      port.on("message", (message) => {
        this.onData.fire(message);
      });
    }
    listen(callback) {
      return this.onData.event(callback);
    }
  }
  exports.PortMessageReader = PortMessageReader;

  class PortMessageWriter extends api_1.AbstractMessageWriter {
    port;
    errorCount;
    constructor(port) {
      super();
      this.port = port;
      this.errorCount = 0;
      port.on("close", () => this.fireClose());
      port.on("error", (error) => this.fireError(error));
    }
    write(msg) {
      try {
        this.port.postMessage(msg);
        return Promise.resolve();
      } catch (error) {
        this.handleError(error, msg);
        return Promise.reject(error);
      }
    }
    handleError(error, msg) {
      this.errorCount++;
      this.fireError(error, msg, this.errorCount);
    }
    end() {}
  }
  exports.PortMessageWriter = PortMessageWriter;

  class SocketMessageReader extends api_1.ReadableStreamMessageReader {
    constructor(socket, encoding = "utf-8") {
      super((0, ril_1.default)().stream.asReadableStream(socket), encoding);
    }
  }
  exports.SocketMessageReader = SocketMessageReader;

  class SocketMessageWriter extends api_1.WriteableStreamMessageWriter {
    socket;
    constructor(socket, options) {
      super((0, ril_1.default)().stream.asWritableStream(socket), options);
      this.socket = socket;
    }
    dispose() {
      super.dispose();
      this.socket.destroy();
    }
  }
  exports.SocketMessageWriter = SocketMessageWriter;

  class StreamMessageReader extends api_1.ReadableStreamMessageReader {
    constructor(readable, encoding) {
      super((0, ril_1.default)().stream.asReadableStream(readable), encoding);
    }
  }
  exports.StreamMessageReader = StreamMessageReader;

  class StreamMessageWriter extends api_1.WriteableStreamMessageWriter {
    constructor(writable, options) {
      super((0, ril_1.default)().stream.asWritableStream(writable), options);
    }
  }
  exports.StreamMessageWriter = StreamMessageWriter;
  var XDG_RUNTIME_DIR = process.env["XDG_RUNTIME_DIR"];
  var safeIpcPathLengths = new Map([
    ["linux", 107],
    ["darwin", 102]
  ]);
  function generateRandomPipeName() {
    if (process.platform === "win32") {
      return `\\\\.\\pipe\\lsp-${(0, crypto_1.randomBytes)(16).toString("hex")}-sock`;
    }
    let randomLength = 32;
    const fixedLength = "/lsp-.sock".length;
    const tmpDir = fs.realpathSync(XDG_RUNTIME_DIR ?? os.tmpdir());
    const limit = safeIpcPathLengths.get(process.platform);
    if (limit !== undefined) {
      randomLength = Math.min(limit - tmpDir.length - fixedLength, randomLength);
    }
    if (randomLength < 16) {
      throw new Error(`Unable to generate a random pipe name with ${randomLength} characters.`);
    }
    const randomSuffix = (0, crypto_1.randomBytes)(Math.floor(randomLength / 2)).toString("hex");
    return path.join(tmpDir, `lsp-${randomSuffix}.sock`);
  }
  function createClientPipeTransport(pipeName, encoding = "utf-8") {
    let connectResolve;
    const connected = new Promise((resolve, _reject) => {
      connectResolve = resolve;
    });
    return new Promise((resolve, reject) => {
      const server = (0, net_1.createServer)((socket) => {
        server.close();
        connectResolve([
          new SocketMessageReader(socket, encoding),
          new SocketMessageWriter(socket, encoding)
        ]);
      });
      server.on("error", reject);
      server.listen(pipeName, () => {
        server.removeListener("error", reject);
        resolve({
          onConnected: () => {
            return connected;
          },
          close: () => {
            server.close();
          }
        });
      });
    });
  }
  function createServerPipeTransport(pipeName, encoding = "utf-8") {
    const socket = (0, net_1.createConnection)(pipeName);
    return [
      new SocketMessageReader(socket, encoding),
      new SocketMessageWriter(socket, encoding)
    ];
  }
  function createClientSocketTransport(port, encoding = "utf-8") {
    let connectResolve;
    const connected = new Promise((resolve, _reject) => {
      connectResolve = resolve;
    });
    return new Promise((resolve, reject) => {
      const server = (0, net_1.createServer)((socket) => {
        server.close();
        connectResolve([
          new SocketMessageReader(socket, encoding),
          new SocketMessageWriter(socket, encoding)
        ]);
      });
      server.on("error", reject);
      server.listen(port, "127.0.0.1", () => {
        server.removeListener("error", reject);
        const address = server.address();
        if (address === null || typeof address === "string") {
          reject(new Error(`Unexpected server address: ${address}`));
          return;
        }
        const boundPort = address.port;
        resolve({
          port: () => boundPort,
          onConnected: () => {
            return connected;
          },
          close: () => {
            server.close();
          }
        });
      });
    });
  }
  function createServerSocketTransport(port, encoding = "utf-8") {
    const socket = (0, net_1.createConnection)(port, "127.0.0.1");
    return [
      new SocketMessageReader(socket, encoding),
      new SocketMessageWriter(socket, encoding)
    ];
  }
  function isReadableStream(value) {
    const candidate = value;
    return candidate.read !== undefined && candidate.addListener !== undefined;
  }
  function isWritableStream(value) {
    const candidate = value;
    return candidate.write !== undefined && candidate.addListener !== undefined;
  }
  function createMessageConnection(input, output, logger, options) {
    if (!logger) {
      logger = api_1.NullLogger;
    }
    const reader = isReadableStream(input) ? new StreamMessageReader(input) : input;
    const writer = isWritableStream(output) ? new StreamMessageWriter(output) : output;
    if (api_1.ConnectionStrategy.is(options)) {
      options = { connectionStrategy: options };
    }
    return (0, api_1.createMessageConnection)(reader, writer, logger, options);
  }
});

// projects/doup_plugin_ts/gen/ecosystem/bindings.ts
var exports_bindings = {};
__export(exports_bindings, {
  ErrContainer: () => ErrContainer,
  ErrHTTP: () => ErrHTTP,
  ErrInvalidConfig: () => ErrInvalidConfig,
  ErrInvalidInput: () => ErrInvalidInput,
  ErrInvalidResponse: () => ErrInvalidResponse,
  ErrInvalidWorkspace: () => ErrInvalidWorkspace,
  ErrIo: () => ErrIo,
  ErrNotFound: () => ErrNotFound,
  ErrOther: () => ErrOther,
  ErrRunExited: () => ErrRunExited,
  ErrRunFailed: () => ErrRunFailed,
  ErrRunInvalidRequest: () => ErrRunInvalidRequest,
  ErrRunNotPermitted: () => ErrRunNotPermitted,
  ErrUnsupported: () => ErrUnsupported,
  ExportsClient: () => ExportsClient,
  ImportsClient: () => ImportsClient,
  documentJSON: () => documentJSON,
  newComponent: () => newComponent,
  newPeer: () => newPeer
});

// projects/doup_plugin_ts/gen/notes/bindings.ts
var exports_bindings2 = {};
__export(exports_bindings2, {
  ErrContainer: () => ErrContainer2,
  ErrHTTP: () => ErrHTTP2,
  ErrInvalidConfig: () => ErrInvalidConfig2,
  ErrInvalidInput: () => ErrInvalidInput2,
  ErrInvalidResponse: () => ErrInvalidResponse2,
  ErrInvalidWorkspace: () => ErrInvalidWorkspace2,
  ErrIo: () => ErrIo2,
  ErrNotFound: () => ErrNotFound2,
  ErrOther: () => ErrOther2,
  ErrUnsupported: () => ErrUnsupported2,
  ExportsClient: () => ExportsClient2,
  ImportsClient: () => ImportsClient2,
  documentJSON: () => documentJSON2,
  newComponent: () => newComponent2,
  newPeer: () => newPeer2
});

// projects/doup_plugin_ts/gen/platform/bindings.ts
var exports_bindings3 = {};
__export(exports_bindings3, {
  ErrContainer: () => ErrContainer3,
  ErrHTTP: () => ErrHTTP3,
  ErrInvalidConfig: () => ErrInvalidConfig3,
  ErrInvalidInput: () => ErrInvalidInput3,
  ErrInvalidResponse: () => ErrInvalidResponse3,
  ErrInvalidWorkspace: () => ErrInvalidWorkspace3,
  ErrIo: () => ErrIo3,
  ErrNotFound: () => ErrNotFound3,
  ErrOther: () => ErrOther3,
  ErrUnsupported: () => ErrUnsupported3,
  ExportsClient: () => ExportsClient3,
  ImportsClient: () => ImportsClient3,
  documentJSON: () => documentJSON3,
  newComponent: () => newComponent3,
  newPeer: () => newPeer3
});

// projects/doup_plugin_ts/src/stdio.ts
import { format } from "util";
var protocolWrite = process.stdout.write.bind(process.stdout);
var stderrWrite = process.stderr.write.bind(process.stderr);
var sink;
function toStderr(line) {
  stderrWrite(line.endsWith(`
`) ? line : `${line}
`);
}
function setConsoleSink(s) {
  sink = s;
}
var installed = false;
function guardStdout() {
  if (installed)
    return;
  installed = true;
  process.stdout.write = (chunk, ...rest) => stderrWrite(chunk, ...rest);
  const levels = [
    ["debug", "debug"],
    ["log", "info"],
    ["info", "info"],
    ["warn", "warn"],
    ["error", "error"]
  ];
  for (const [method, level] of levels) {
    console[method] = (...args) => {
      const message = format(...args);
      if (sink)
        sink(level, message);
      else
        toStderr(message);
    };
  }
}

// projects/doup_jsonrpc_ts/src/conn.ts
var import_node2 = __toESM(require_main(), 1);
import { AsyncLocalStorage } from "async_hooks";

// projects/doup_jsonrpc_ts/src/errors.ts
var CODE_PARSE_ERROR = -32700;
var CODE_INVALID_REQUEST = -32600;
var CODE_METHOD_NOT_FOUND = -32601;
var CODE_INVALID_PARAMS = -32602;
var CODE_INTERNAL_ERROR = -32603;

class RpcError extends Error {
  code;
  data;
  constructor(code, message, data) {
    super(message);
    this.name = "RpcError";
    this.code = code;
    this.data = data;
  }
}

class ErrorDecl {
  code;
  message;
  data;
  constructor(code, message, data) {
    this.code = code;
    this.message = message;
    this.data = data;
  }
  error(message, data) {
    return new RpcError(this.code, message ?? this.message, data ?? this.data);
  }
  is(err) {
    return err instanceof RpcError && err.code === this.code;
  }
}

class ConnectionClosedError extends Error {
  constructor(reason) {
    super(reason ? `the connection closed: ${reason.message}` : "the connection closed", { cause: reason });
    this.name = "ConnectionClosedError";
  }
}

class ProtocolError extends Error {
  constructor(reason) {
    super(`jsonrpc protocol error: ${reason}`);
    this.name = "ProtocolError";
  }
}

// projects/doup_jsonrpc_ts/src/framing.ts
var import_node = __toESM(require_main(), 1);
var encoder = new TextEncoder;
var decoder = new TextDecoder;
function frame(message) {
  const body = encoder.encode(JSON.stringify(message));
  const header = encoder.encode(`Content-Length: ${body.byteLength}\r
\r
`);
  const out = new Uint8Array(header.byteLength + body.byteLength);
  out.set(header, 0);
  out.set(body, header.byteLength);
  return out;
}

class FrameWriter extends import_node.AbstractMessageWriter {
  #stream;
  #queue = Promise.resolve();
  #errors = 0;
  #ended = false;
  constructor(stream) {
    super();
    this.#stream = stream;
  }
  write(msg) {
    return this.writeRaw(msg).catch((err) => {
      this.#errors++;
      this.fireError(err, msg, this.#errors);
      throw err;
    });
  }
  writeRaw(message) {
    const data = frame(message);
    const next = this.#queue.then(async () => {
      if (this.#ended)
        return;
      await this.#stream.write(data);
    });
    this.#queue = next.catch(() => {});
    return next;
  }
  end() {
    if (this.#ended)
      return;
    this.#ended = true;
    this.#queue.then(() => this.#stream.close?.());
  }
}

class FrameReader extends import_node.AbstractMessageReader {
  #stream;
  #writer;
  #error;
  #disposed = false;
  #input;
  #delivered = 0;
  #handled = 0;
  constructor(stream, writer) {
    super();
    this.#stream = stream;
    this.#writer = writer;
  }
  handled() {
    this.#handled++;
  }
  get error() {
    return this.#error;
  }
  listen(callback) {
    this.#read(callback);
    return import_node.Disposable.create(() => this.dispose());
  }
  dispose() {
    if (this.#disposed)
      return;
    this.#disposed = true;
    this.#input?.return?.()?.catch?.(() => {});
    super.dispose();
  }
  async#read(callback) {
    let buffer = new Uint8Array(0);
    try {
      this.#input = this.#stream.input[Symbol.asyncIterator]();
      for (;; ) {
        const next = await this.#input.next();
        if (next.done || this.#disposed)
          break;
        const chunk = next.value;
        const bytes = typeof chunk === "string" ? encoder.encode(chunk) : chunk;
        const joined = new Uint8Array(buffer.byteLength + bytes.byteLength);
        joined.set(buffer, 0);
        joined.set(bytes, buffer.byteLength);
        buffer = joined;
        for (;; ) {
          const parsed = nextFrame(buffer);
          if (!parsed)
            break;
          buffer = buffer.subarray(parsed.end);
          this.#handle(parsed.body, callback);
        }
      }
    } catch (err) {
      this.#error = err instanceof ProtocolError ? err : new ProtocolError(String(err));
      this.fireError(this.#error);
    }
    for (let idle = 0;this.#handled < this.#delivered && !this.#disposed && idle < 10; ) {
      const before = this.#handled;
      await new Promise((resolve) => setImmediate(resolve));
      idle = this.#handled === before ? idle + 1 : 0;
    }
    this.fireClose();
  }
  #handle(body, callback) {
    let message;
    try {
      message = JSON.parse(decoder.decode(body));
    } catch {
      this.#answer(CODE_PARSE_ERROR, "parse error: the message isn't JSON");
      return;
    }
    if (Array.isArray(message)) {
      this.#answer(CODE_INVALID_REQUEST, "invalid request: batches are not supported");
      return;
    }
    if (message?.jsonrpc !== "2.0") {
      this.#answer(CODE_INVALID_REQUEST, `invalid request: "jsonrpc" must be "2.0"`);
      return;
    }
    if (!isMessage(message)) {
      this.#answer(CODE_INVALID_REQUEST, "invalid request: neither a request, a notification nor a response");
      return;
    }
    if (message.method === "$/cancelRequest")
      return;
    this.#delivered++;
    callback(message);
  }
  #answer(code, message) {
    return this.#writer.writeRaw({ jsonrpc: "2.0", id: null, error: { code, message } }).catch(() => {});
  }
}
function nextFrame(buffer) {
  const headerEnd = indexOfCRLFCRLF(buffer);
  if (headerEnd < 0) {
    if (buffer.byteLength > 64 * 1024)
      throw new ProtocolError("a header part is over 64 KiB");
    return;
  }
  const header = decoder.decode(buffer.subarray(0, headerEnd));
  let length;
  for (const line of header.split(`\r
`)) {
    const colon = line.indexOf(":");
    if (colon < 0)
      throw new ProtocolError(`a header line has no ':': ${JSON.stringify(line)}`);
    if (line.slice(0, colon).trim().toLowerCase() === "content-length") {
      const value = line.slice(colon + 1).trim();
      if (!/^\d+$/.test(value))
        throw new ProtocolError(`an invalid Content-Length: ${JSON.stringify(value)}`);
      length = Number(value);
    }
  }
  if (length === undefined)
    throw new ProtocolError("a header part has no Content-Length field");
  const start = headerEnd + 4;
  if (buffer.byteLength < start + length)
    return;
  return { body: buffer.subarray(start, start + length), end: start + length };
}
function indexOfCRLFCRLF(buffer) {
  for (let i = 0;i + 3 < buffer.byteLength; i++) {
    if (buffer[i] === 13 && buffer[i + 1] === 10 && buffer[i + 2] === 13 && buffer[i + 3] === 10)
      return i;
  }
  return -1;
}
function isID(v) {
  return typeof v === "string" || typeof v === "number";
}
function isMessage(v) {
  if (typeof v !== "object" || v === null)
    return false;
  const m = v;
  if (typeof m.method === "string") {
    if (m.id !== undefined && !isID(m.id))
      return false;
    return m.params === undefined || typeof m.params === "object";
  }
  if (!("result" in m) && !("error" in m))
    return false;
  return isID(m.id) || m.id === null;
}

// projects/doup_jsonrpc_ts/src/types.ts
var string = { kind: "string" };
var integer = { kind: "integer" };
var boolean = { kind: "boolean" };
var any = { kind: "any" };
function list(elem) {
  return { kind: "list", elem };
}
function map(elem) {
  return { kind: "map", elem };
}
function nullable(of) {
  return { kind: "nullable", of };
}
function ref(get) {
  return { kind: "ref", get };
}
function field(name, type, required) {
  return { name, type, required };
}
function record(name, fields, impliedTag) {
  return impliedTag ? { kind: "record", name, fields, impliedTag } : { kind: "record", name, fields };
}
function enumOf(name, values) {
  return { kind: "enum", name, values };
}
class CheckError extends Error {
  path;
  reason;
  constructor(path, reason) {
    super(`${path}: ${reason}`);
    this.name = "CheckError";
    this.path = path;
    this.reason = reason;
  }
}
function decode(type, value, path = "$") {
  return walk(type, value, path, "decode");
}
function encode(type, value, path = "$") {
  return walk(type, value, path, "encode");
}
function walk(type, value, path, mode) {
  switch (type.kind) {
    case "string":
      if (typeof value !== "string")
        throw new CheckError(path, `${describe(value)} isn't a string`);
      return value;
    case "boolean":
      if (typeof value !== "boolean")
        throw new CheckError(path, `${describe(value)} isn't a boolean`);
      return value;
    case "number":
      if (typeof value !== "number" || !Number.isFinite(value)) {
        throw new CheckError(path, `${describe(value)} isn't a number`);
      }
      return value;
    case "integer":
      if (typeof value !== "number" || !Number.isInteger(value)) {
        throw new CheckError(path, `${describe(value)} isn't an integer`);
      }
      return value;
    case "any":
    case "raw":
      if (value === undefined)
        throw new CheckError(path, "a JSON value is missing");
      return value;
    case "null":
      if (value !== null)
        throw new CheckError(path, `${describe(value)} isn't null`);
      return null;
    case "nullable":
      return value === null ? null : walk(type.of, value, path, mode);
    case "ref":
      return walk(type.get(), value, path, mode);
    case "list": {
      if (!Array.isArray(value))
        throw new CheckError(path, `${describe(value)} isn't a list`);
      return value.map((item, i) => walk(type.elem, item, `${path}[${i}]`, mode));
    }
    case "map": {
      const obj = object(value, path, "a map");
      const out = {};
      for (const [k, v] of Object.entries(obj)) {
        setOwn(out, k, walk(type.elem, v, `${path}[${JSON.stringify(k)}]`, mode));
      }
      return out;
    }
    case "enum":
      if (typeof value !== "string" || !type.values.includes(value)) {
        throw new CheckError(path, `${describe(value)} isn't a ${type.name}, one of ${type.values.map((v) => JSON.stringify(v)).join(", ")}`);
      }
      return value;
    case "record":
      return walkRecord(type, value, path, mode);
    case "union":
      return walkUnion(type, value, path, mode);
  }
}
function walkRecord(type, value, path, mode) {
  const obj = object(value, path, `a ${type.name}`);
  const out = {};
  const tag = type.impliedTag;
  if (tag) {
    const got = own(obj, tag.name);
    if (mode === "decode" && got !== undefined && got !== tag.value) {
      throw new CheckError(`${path}.${tag.name}`, `${describe(got)} isn't ${JSON.stringify(tag.value)}`);
    }
    if (mode === "encode")
      setOwn(out, tag.name, tag.value);
  }
  for (const f of type.fields) {
    const v = own(obj, f.name);
    const at = `${path}.${f.name}`;
    if (v === undefined || v === null && !f.required) {
      if (f.required)
        throw new CheckError(at, `the required member ${f.name} is missing`);
      continue;
    }
    setOwn(out, f.name, walk(f.type, v, at, mode));
  }
  return out;
}
function walkUnion(type, value, path, mode) {
  const obj = object(value, path, `a ${type.name}`);
  const tag = own(obj, type.tag);
  const at = `${path}.${type.tag}`;
  if (typeof tag !== "string") {
    throw new CheckError(at, `the tag ${type.tag} of a ${type.name} is ${tag === undefined ? "missing" : "not a string"}`);
  }
  const variant = Object.hasOwn(type.variants, tag) ? type.variants[tag] : undefined;
  if (!variant) {
    throw new CheckError(at, `${JSON.stringify(tag)} is no variant of ${type.name}, whose tag ${type.tag} is one of ${Object.keys(type.variants).map((v) => JSON.stringify(v)).join(", ")}`);
  }
  const out = walk(variant, obj, path, mode);
  return { [type.tag]: tag, ...out };
}
function setOwn(obj, name, value) {
  Object.defineProperty(obj, name, { value, enumerable: true, writable: true, configurable: true });
}
function own(obj, name) {
  return Object.hasOwn(obj, name) ? obj[name] : undefined;
}
function object(value, path, what) {
  if (typeof value !== "object" || value === null || Array.isArray(value)) {
    throw new CheckError(path, `${describe(value)} isn't ${what}`);
  }
  return value;
}
function describe(value) {
  if (value === undefined)
    return "nothing";
  if (value === null)
    return "null";
  if (Array.isArray(value))
    return "a list";
  if (typeof value === "object")
    return "an object";
  const s = JSON.stringify(value);
  return s.length > 40 ? `${s.slice(0, 37)}...` : s;
}

// projects/doup_jsonrpc_ts/src/conn.ts
var GeneratedCodeVersion1 = 1;
function requireVersion(version) {
  if (version !== GeneratedCodeVersion1) {
    throw new Error(`@doup/jsonrpc doesn't support bindings generated for version ${version}, only version 1`);
  }
}
var discoverMethod = {
  name: "rpc.discover",
  kind: "request",
  paramStructure: "by-name",
  params: [],
  result: { kind: "any" }
};
function requireHandlers(handlers, methods, what) {
  for (const name of methods) {
    if (typeof handlers[name] !== "function") {
      throw new TypeError(`${what} have no handler for ${name}`);
    }
  }
}
var callStore = new AsyncLocalStorage;
var stderrLogger = {
  error: (m) => writeStderr("error", m),
  warn: (m) => writeStderr("warn", m),
  info: () => {},
  log: () => {}
};
function writeStderr(level, message) {
  process.stderr.write(`@doup/jsonrpc ${level}: ${message}
`);
}

class Conn {
  #conn;
  #reader;
  #writer;
  #handlers = new Set;
  #waiting = new Set;
  #table = { methods: {} };
  #closedReason;
  #isClosed = false;
  #closed;
  #resolveClosed;
  constructor(stream, opts = {}) {
    this.#closed = new Promise((resolve) => {
      this.#resolveClosed = resolve;
    });
    this.#writer = new FrameWriter(stream);
    this.#reader = new FrameReader(stream, this.#writer);
    this.#conn = import_node2.createMessageConnection(this.#reader, this.#writer, opts.logger ?? stderrLogger, {
      messageStrategy: {
        handleMessage: (message, next) => {
          try {
            next(message);
          } finally {
            this.#reader.handled();
          }
        }
      }
    });
    this.#conn.onRequest((method, params) => this.#onRequest(method, params));
    this.#conn.onNotification((method, params) => this.#onNotification(method, params));
    this.#conn.onClose(() => this.#end(this.#reader.error));
  }
  listen(table) {
    this.#table = table;
    this.#conn.listen();
  }
  get closed() {
    return this.#closed;
  }
  get pendingCalls() {
    return this.#waiting.size;
  }
  close() {
    this.#end(undefined);
  }
  async call(desc, params, opts = {}) {
    const args = this.#encodeParams(desc, params, opts.meta);
    if (this.#isClosed)
      throw new ConnectionClosedError(this.#closedReason);
    opts.signal?.throwIfAborted();
    const sent = this.#conn.sendRequest(desc.name, ...args);
    let raw;
    try {
      raw = await this.#race(sent, opts.signal);
    } catch (err) {
      if (opts.signal?.aborted && err === opts.signal.reason)
        throw err;
      if (err instanceof ConnectionClosedError)
        throw err;
      if (this.#isClosed)
        throw new ConnectionClosedError(this.#closedReason);
      if (err instanceof import_node2.ResponseError)
        throw new RpcError(err.code, err.message, err.data);
      throw err;
    }
    if (desc.result === undefined)
      return;
    try {
      return decode(desc.result, raw);
    } catch (err) {
      throw new RpcError(CODE_INTERNAL_ERROR, `invalid result of ${desc.name}: ${err.message}`);
    }
  }
  async notify(desc, params, opts = {}) {
    const args = this.#encodeParams(desc, params, opts.meta);
    if (this.#isClosed)
      throw new ConnectionClosedError(this.#closedReason);
    await this.#conn.sendNotification(desc.name, ...args);
  }
  #race(p, signal) {
    return new Promise((resolve, reject) => {
      const fail = (err) => {
        done();
        reject(err);
      };
      const onAbort = () => fail(signal.reason);
      const done = () => {
        signal?.removeEventListener("abort", onAbort);
        this.#waiting.delete(fail);
      };
      signal?.addEventListener("abort", onAbort, { once: true });
      this.#waiting.add(fail);
      p.then((v) => {
        done();
        resolve(v);
      }, fail);
    });
  }
  #encodeParams(desc, given, meta) {
    const params = given;
    const values = {};
    for (const p of desc.params) {
      const v = params === undefined ? undefined : own(params, p.name);
      if (v === undefined || v === null && !p.required) {
        if (p.required)
          throw new CheckError(`${desc.name}.${p.name}`, `the required param ${p.name} is missing`);
        continue;
      }
      setOwn(values, p.name, encode(p.type, v, `${desc.name}.${p.name}`));
    }
    if (desc.paramStructure === "by-position") {
      const positional = [];
      let last = -1;
      desc.params.forEach((p, i) => {
        if (Object.hasOwn(values, p.name))
          last = i;
      });
      for (let i = 0;i <= last; i++) {
        const p = desc.params[i];
        positional.push(Object.hasOwn(values, p.name) ? values[p.name] : null);
      }
      return [import_node2.ParameterStructures.byPosition, ...positional];
    }
    const sent = meta ?? outgoingMeta();
    if (sent && Object.keys(sent).length > 0)
      values._meta = sent;
    return Object.keys(values).length > 0 ? [import_node2.ParameterStructures.byName, values] : [];
  }
  async#onRequest(method, params) {
    try {
      return await this.#request(method, params);
    } catch (err) {
      throw toResponseError(err);
    }
  }
  async#request(method, params) {
    if (method === "rpc.discover" && this.#table.document !== undefined) {
      return JSON.parse(this.#table.document);
    }
    const m = Object.hasOwn(this.#table.methods, method) ? this.#table.methods[method] : undefined;
    if (!m)
      throw new import_node2.ResponseError(CODE_METHOD_NOT_FOUND, `method not found: ${method}`);
    if (m.desc.kind === "notification") {
      throw new import_node2.ResponseError(CODE_INVALID_REQUEST, `invalid request: ${method} is a notification, so must not have an id`);
    }
    let decoded;
    try {
      decoded = decodeParams(m.desc, params);
    } catch (err) {
      throw toResponseError(err);
    }
    let result;
    try {
      result = await this.#run(m, decoded);
    } catch (err) {
      throw toResponseError(err);
    }
    if (m.desc.result === undefined)
      return null;
    try {
      return encode(m.desc.result, result, `the result of ${method}`);
    } catch (err) {
      throw new import_node2.ResponseError(CODE_INTERNAL_ERROR, `the result could not be encoded: ${err.message}`);
    }
  }
  async#onNotification(method, params) {
    const m = Object.hasOwn(this.#table.methods, method) ? this.#table.methods[method] : undefined;
    if (!m || m.desc.kind !== "notification")
      return;
    let decoded;
    try {
      decoded = decodeParams(m.desc, params);
    } catch {
      return;
    }
    try {
      await this.#run(m, decoded);
    } catch (err) {
      writeStderr("error", `the ${method} handler failed: ${err?.message ?? String(err)}`);
    }
  }
  async#run(m, decoded) {
    const controller = new AbortController;
    if (this.#isClosed)
      controller.abort(new ConnectionClosedError(this.#closedReason));
    this.#handlers.add(controller);
    try {
      const ctx = { signal: controller.signal, meta: decoded.meta };
      return await callStore.run({ meta: decoded.meta }, () => m.handle(decoded.params, ctx));
    } finally {
      this.#handlers.delete(controller);
    }
  }
  #end(reason) {
    if (this.#isClosed)
      return;
    this.#isClosed = true;
    this.#closedReason = reason;
    for (const controller of this.#handlers)
      controller.abort(new ConnectionClosedError(reason));
    for (const fail of this.#waiting)
      fail(new ConnectionClosedError(reason));
    this.#waiting.clear();
    this.#writer.end();
    this.#conn.dispose();
    this.#reader.dispose();
    this.#resolveClosed(reason);
  }
}
function serve(stream, makeTable, opts) {
  const conn = new Conn(stream, opts);
  conn.listen(makeTable(conn));
  return conn;
}
function outgoingMeta() {
  const meta = callStore.getStore()?.meta;
  if (!meta)
    return;
  const out = {};
  if (meta.traceparent !== undefined)
    out.traceparent = meta.traceparent;
  if (meta.tracestate !== undefined)
    out.tracestate = meta.tracestate;
  return Object.keys(out).length > 0 ? out : undefined;
}
function decodeParams(desc, params) {
  let obj = {};
  let meta;
  if (Array.isArray(params)) {
    if (desc.paramStructure === "by-name") {
      throw invalidParams(`${desc.name} takes its params by name, as an object`);
    }
    if (params.length > desc.params.length) {
      throw invalidParams(`${desc.name} takes at most ${desc.params.length} params, got ${params.length}`);
    }
    params.forEach((v, i) => {
      setOwn(obj, desc.params[i].name, v);
    });
  } else if (typeof params === "object" && params !== null) {
    if (desc.paramStructure === "by-position") {
      throw invalidParams(`${desc.name} takes its params by position, as an array`);
    }
    obj = { ...params };
    if ("_meta" in obj) {
      const m = obj._meta;
      delete obj._meta;
      if (typeof m === "object" && m !== null && !Array.isArray(m)) {
        meta = {};
        for (const [k, v] of Object.entries(m)) {
          if ((k === "traceparent" || k === "tracestate") && typeof v !== "string")
            continue;
          meta[k] = v;
        }
      }
    }
  } else if (params !== undefined && params !== null) {
    throw invalidParams("params must be an object or an array");
  }
  const out = {};
  for (const p of desc.params) {
    const v = own(obj, p.name);
    if (v === undefined || v === null && !p.required) {
      if (p.required)
        throw invalidParams(`${desc.name} requires the param ${JSON.stringify(p.name)}`);
      continue;
    }
    try {
      setOwn(out, p.name, decode(p.type, v, p.name));
    } catch (err) {
      throw invalidParams(err.message);
    }
  }
  return { params: out, meta };
}
function invalidParams(message) {
  return new import_node2.ResponseError(CODE_INVALID_PARAMS, `invalid params: ${message}`);
}
function toResponseError(err) {
  if (err instanceof import_node2.ResponseError)
    return err;
  if (err instanceof RpcError)
    return new import_node2.ResponseError(err.code, err.message, err.data);
  const message = err instanceof Error ? err.message : String(err);
  return new import_node2.ResponseError(CODE_INTERNAL_ERROR, message);
}
// projects/doup_jsonrpc_ts/src/stream.ts
function fromNode(input, output, write) {
  return {
    input,
    write: (data) => new Promise((resolve, reject) => {
      const done = (err) => err ? reject(err) : resolve();
      if (write)
        write(data, done);
      else
        output.write(data, done);
    }),
    close: () => {
      if (output !== process.stdout && output !== process.stderr)
        output.end();
    }
  };
}
// projects/doup_plugin_ts/gen/ecosystem/bindings.ts
var generatedCodeVersion = GeneratedCodeVersion1;
requireVersion(generatedCodeVersion);
var $Dependency = record("Dependency", [
  field("name", string, true),
  field("registry", nullable(string), true),
  field("occurrences", list(ref(() => $Occurrence)), true),
  field("currentVersion", string, true)
]);
var $Occurrence = record("Occurrence", [
  field("manifestPath", string, true),
  field("lockPath", nullable(string), true),
  field("currentVersion", string, true),
  field("lockedVersion", nullable(string), true)
]);
var $Versions = record("Versions", [
  field("next", string, true),
  field("latest", nullable(string), false)
]);
var $ReleaseNote = record("ReleaseNote", [
  field("version", string, true),
  field("url", string, true),
  field("body", nullable(string), true)
]);
var $ReleaseSource = record("ReleaseSource", [
  field("notes", string, true),
  field("source", map(any), true),
  field("versions", list(string), true)
]);
var $RunRequest = record("RunRequest", [
  field("image", string, true),
  field("entrypoint", list(string), false),
  field("command", list(string), true),
  field("env", map(string), false),
  field("workingDir", string, false)
]);
var $RunOutput = record("RunOutput", [
  field("stdout", string, true),
  field("stderr", string, true)
]);
var $PluginErrorData = record("PluginErrorData", [
  field("causes", list(string), true)
]);
var $RunInvalidRequestData = record("RunInvalidRequestData", [
  field("problems", list(string), true)
]);
var $RunFailedData = record("RunFailedData", [
  field("reason", string, true)
]);
var $RunExitedData = record("RunExitedData", [
  field("code", nullable(integer), true),
  field("stdout", string, true),
  field("stderr", string, true)
]);
var $LookupVersionsParams = record("LookupVersionsParams", [
  field("dependency", ref(() => $Dependency), true)
]);
var $FetchReleaseNotesParams = record("FetchReleaseNotesParams", [
  field("dependency", ref(() => $Dependency), true),
  field("to", string, true)
]);
var $ResolveSourcesParams = record("ResolveSourcesParams", [
  field("dependency", ref(() => $Dependency), true),
  field("versions", list(string), true)
]);
var $ApplyUpdatesParams = record("ApplyUpdatesParams", [
  field("dependency", ref(() => $Dependency), true),
  field("to", string, true)
]);
var $HostLogLevel = enumOf("HostLogLevel", ["debug", "info", "warn", "error"]);
var $HostLogParams = record("HostLogParams", [
  field("level", ref(() => $HostLogLevel), true),
  field("message", string, true),
  field("attributes", map(any), false)
]);
var $HostRunParams = record("HostRunParams", [
  field("request", ref(() => $RunRequest), true)
]);
var ErrInvalidConfig = new ErrorDecl(-32020, "The plugin's config is invalid.", JSON.parse('{"causes":[]}'));
var ErrInvalidInput = new ErrorDecl(-32021, "An argument is invalid.", JSON.parse('{"causes":[]}'));
var ErrInvalidWorkspace = new ErrorDecl(-32022, "The workspace holds something the plugin can't understand.", JSON.parse('{"causes":[]}'));
var ErrNotFound = new ErrorDecl(-32023, "Something the method needed doesn't exist.", JSON.parse('{"causes":[]}'));
var ErrHTTP = new ErrorDecl(-32024, "An HTTP request failed.", JSON.parse('{"causes":[]}'));
var ErrInvalidResponse = new ErrorDecl(-32025, "A remote service, or the host, answered with something the plugin can't understand.", JSON.parse('{"causes":[]}'));
var ErrIo = new ErrorDecl(-32026, "A file couldn't be read or written.", JSON.parse('{"causes":[]}'));
var ErrContainer = new ErrorDecl(-32027, "Running a tool through host.run failed.", JSON.parse('{"causes":[]}'));
var ErrUnsupported = new ErrorDecl(-32028, "The plugin doesn't implement this optional method.", JSON.parse('{"causes":[]}'));
var ErrOther = new ErrorDecl(-32029, "Something else went wrong.", JSON.parse('{"causes":[]}'));
var ErrRunNotPermitted = new ErrorDecl(-32040, "Tools may only be run while handling applyUpdates.", undefined);
var ErrRunInvalidRequest = new ErrorDecl(-32041, "The tool request is invalid.", JSON.parse('{"problems":[]}'));
var ErrRunFailed = new ErrorDecl(-32042, "The tool couldn't be run.", JSON.parse('{"reason":""}'));
var ErrRunExited = new ErrorDecl(-32043, "The tool exited with a non-zero code.", JSON.parse('{"code":null,"stdout":"","stderr":""}'));
var documentJSON = `{
  "openrpc": "2.0.0-rc1",
  "info": {
    "title": "doup ecosystem plugin",
    "version": "0.1.0",
    "description": "The interface of a doup ecosystem plugin: a plugin that knows a package\\necosystem, eg: cargo or npm. It discovers the dependencies of a workspace,\\nlooks up their new versions & release notes, & applies updates, running\\ntools through the host when it needs to.\\n\\nThe plugin runs in its own container, started by the doup host on one\\nworkspace, mounted at \`/workspace\`. The host calls the plugin's exports & the\\nplugin calls the host's imports, over the container's standard input &\\noutput. The plugin writes nothing but messages to its standard output, its\\ndiagnostics go to its standard error, & it exits once its standard input\\ncloses.\\n\\nThe plugin is configured by the env vars its container starts with, one per\\nentry of its config, named after the entry's key upper-cased, eg:\\n\`github_token\` as \`GITHUB_TOKEN\`. A string is given as is, a number as its\\ndecimal digits & a boolean as \`true\` or \`false\`. The config has the repo\\nconfig's shared config merged in & the container has the usual env vars too,\\nso a plugin ignores any var it doesn't know. A plugin that can't use its\\nconfig either writes why to its standard error & exits non-zero, or fails\\nits calls with an \`InvalidConfig\` error.\\n\\nEvery error a plugin declares carries \`data: { causes: [string] }\`, the\\nmessages of the error's causes, outermost first. Its own message only\\ndescribes its own context, eg: \\"failed to read Cargo.toml\\".\\n\\nA plugin may depend on notes plugins, which read the release notes it has\\nnone for from where they are published, eg: a forge's releases. It declares\\neach in its image, as a label \`dev.doup.notes.<name>\`, where \`<name>\`\\nmatches \`[a-z][a-z0-9-]*\` & is what \`resolveSources\` names it by. The\\nlabel's value is the notes plugin's image pinned by digest, eg:\\n\`ghcr.io/acme/notes-github@sha256:...\` or the short name of an official one,\\neg: \`github@sha256:...\`, or a local image ID (\`sha256:...\`). The notes\\nplugin runs with the plugin's config, secrets & network, & the host calls\\nit, never the plugin.\\n",
    "license": {
      "name": "MIT",
      "url": "https://opensource.org/license/mit"
    }
  },
  "protocol": {
    "transport": "stdio",
    "framing": "content-length",
    "serialization": "json"
  },
  "exports": [
    {
      "name": "discoverDeps",
      "summary": "Discovers the workspace's dependencies.",
      "description": "Returns every dependency of the workspace mounted at \`/workspace\`. A\\ndependency that occurs in many manifests, eg: in a monorepo, is returned\\nonce, with an occurrence per manifest.\\n",
      "tags": [
        {
          "$ref": "#/components/tags/Plugin"
        }
      ],
      "paramStructure": "by-name",
      "params": [],
      "result": {
        "name": "dependencies",
        "description": "Every dependency found in the workspace.",
        "schema": {
          "type": "array",
          "items": {
            "$ref": "#/components/schemas/Dependency"
          }
        }
      },
      "errors": [
        {
          "$ref": "#/components/errors/InvalidConfig"
        },
        {
          "$ref": "#/components/errors/InvalidInput"
        },
        {
          "$ref": "#/components/errors/InvalidWorkspace"
        },
        {
          "$ref": "#/components/errors/NotFound"
        },
        {
          "$ref": "#/components/errors/Http"
        },
        {
          "$ref": "#/components/errors/InvalidResponse"
        },
        {
          "$ref": "#/components/errors/Io"
        },
        {
          "$ref": "#/components/errors/Container"
        },
        {
          "$ref": "#/components/errors/Unsupported"
        },
        {
          "$ref": "#/components/errors/Other"
        }
      ],
      "examples": [
        {
          "name": "discoverDepsExample",
          "description": "A workspace whose two manifests both depend on serde.",
          "params": [],
          "result": {
            "name": "dependencies",
            "value": [
              {
                "name": "serde",
                "registry": null,
                "occurrences": [
                  {
                    "manifestPath": "a/Cargo.toml",
                    "lockPath": "Cargo.lock",
                    "currentVersion": "^1.0.100",
                    "lockedVersion": "1.0.100"
                  },
                  {
                    "manifestPath": "b/Cargo.toml",
                    "lockPath": "Cargo.lock",
                    "currentVersion": "^1.0.99",
                    "lockedVersion": "1.0.100"
                  }
                ],
                "currentVersion": "1.0.100"
              }
            ]
          }
        }
      ]
    },
    {
      "name": "lookupVersions",
      "summary": "Looks up a dependency's new versions.",
      "description": "Returns the dependency's next version, which satisfies the constraints its\\nmanifests declare, & its latest version, which ignores them, when that\\ndiffers. Returns null when the dependency is already up to date.\\n",
      "tags": [
        {
          "$ref": "#/components/tags/Plugin"
        }
      ],
      "paramStructure": "by-name",
      "params": [
        {
          "name": "dependency",
          "description": "A dependency, as \`discoverDeps\` returned it.",
          "required": true,
          "schema": {
            "$ref": "#/components/schemas/Dependency"
          }
        }
      ],
      "result": {
        "name": "versions",
        "description": "The dependency's new versions, or null when it is up to date.",
        "schema": {
          "oneOf": [
            {
              "$ref": "#/components/schemas/Versions"
            },
            {
              "type": "null"
            }
          ]
        }
      },
      "errors": [
        {
          "$ref": "#/components/errors/InvalidConfig"
        },
        {
          "$ref": "#/components/errors/InvalidInput"
        },
        {
          "$ref": "#/components/errors/InvalidWorkspace"
        },
        {
          "$ref": "#/components/errors/NotFound"
        },
        {
          "$ref": "#/components/errors/Http"
        },
        {
          "$ref": "#/components/errors/InvalidResponse"
        },
        {
          "$ref": "#/components/errors/Io"
        },
        {
          "$ref": "#/components/errors/Container"
        },
        {
          "$ref": "#/components/errors/Unsupported"
        },
        {
          "$ref": "#/components/errors/Other"
        }
      ],
      "examples": [
        {
          "name": "lookupVersionsExample",
          "description": "A dependency declared as \`^1.2.3\`, with \`1.4.0\` & \`2.0.0\` published.",
          "params": [
            {
              "name": "dependency",
              "value": {
                "name": "left-pad",
                "registry": null,
                "occurrences": [
                  {
                    "manifestPath": "apps/web/package.json",
                    "lockPath": "apps/web/package-lock.json",
                    "currentVersion": "^1.2.3",
                    "lockedVersion": "1.2.5"
                  }
                ],
                "currentVersion": "1.2.5"
              }
            }
          ],
          "result": {
            "name": "versions",
            "value": {
              "next": "1.4.0",
              "latest": "2.0.0"
            }
          }
        }
      ]
    },
    {
      "name": "fetchReleaseNotes",
      "summary": "Fetches a dependency's release notes.",
      "description": "Returns a note for every version after the dependency's current version,\\nup to & including \`to\`. A note's body is null when the version was\\npublished but the plugin has no notes for it: the host then asks\\n\`resolveSources\` where they can be found, & the plugin's notes plugins.\\n",
      "tags": [
        {
          "$ref": "#/components/tags/Plugin"
        }
      ],
      "paramStructure": "by-name",
      "params": [
        {
          "name": "dependency",
          "description": "A dependency, as \`discoverDeps\` returned it.",
          "required": true,
          "schema": {
            "$ref": "#/components/schemas/Dependency"
          }
        },
        {
          "name": "to",
          "description": "The version to fetch notes up to, \`versions.latest\` when \`lookupVersions\` returned one, else \`versions.next\`.",
          "required": true,
          "schema": {
            "type": "string"
          }
        }
      ],
      "result": {
        "name": "releaseNotes",
        "description": "A note per version.",
        "schema": {
          "type": "array",
          "items": {
            "$ref": "#/components/schemas/ReleaseNote"
          }
        }
      },
      "errors": [
        {
          "$ref": "#/components/errors/InvalidConfig"
        },
        {
          "$ref": "#/components/errors/InvalidInput"
        },
        {
          "$ref": "#/components/errors/InvalidWorkspace"
        },
        {
          "$ref": "#/components/errors/NotFound"
        },
        {
          "$ref": "#/components/errors/Http"
        },
        {
          "$ref": "#/components/errors/InvalidResponse"
        },
        {
          "$ref": "#/components/errors/Io"
        },
        {
          "$ref": "#/components/errors/Container"
        },
        {
          "$ref": "#/components/errors/Unsupported"
        },
        {
          "$ref": "#/components/errors/Other"
        }
      ],
      "examples": [
        {
          "name": "fetchReleaseNotesExample",
          "description": "Notes for \`1.3.0\` & \`1.4.0\` of a dependency at \`1.2.3\`.",
          "params": [
            {
              "name": "dependency",
              "value": {
                "name": "serde",
                "registry": null,
                "occurrences": [
                  {
                    "manifestPath": "Cargo.toml",
                    "lockPath": "Cargo.lock",
                    "currentVersion": "1.2.3",
                    "lockedVersion": "1.2.3"
                  }
                ],
                "currentVersion": "1.2.3"
              }
            },
            {
              "name": "to",
              "value": "1.4.0"
            }
          ],
          "result": {
            "name": "releaseNotes",
            "value": [
              {
                "version": "1.3.0",
                "url": "https://github.com/serde-rs/serde/releases/tag/v1.3.0",
                "body": "- Added \`#[serde(flatten)]\` to enums."
              },
              {
                "version": "1.4.0",
                "url": "https://github.com/serde-rs/serde/releases/tag/v1.4.0",
                "body": "- Faster deserialization of maps."
              }
            ]
          }
        },
        {
          "name": "fetchReleaseNotesWithoutNotesExample",
          "description": "\`1.3.0\` was published, but the plugin has no notes for it.",
          "params": [
            {
              "name": "dependency",
              "value": {
                "name": "serde",
                "registry": null,
                "occurrences": [
                  {
                    "manifestPath": "Cargo.toml",
                    "lockPath": "Cargo.lock",
                    "currentVersion": "1.2.3",
                    "lockedVersion": "1.2.3"
                  }
                ],
                "currentVersion": "1.2.3"
              }
            },
            {
              "name": "to",
              "value": "1.3.0"
            }
          ],
          "result": {
            "name": "releaseNotes",
            "value": [
              {
                "version": "1.3.0",
                "url": "https://crates.io/crates/serde/1.3.0",
                "body": null
              }
            ]
          }
        }
      ]
    },
    {
      "name": "resolveSources",
      "summary": "Says where release notes the plugin has none for can be found. Optional.",
      "description": "Optional: a plugin that doesn't implement it fails with \`Unsupported\`, &\\nthe versions are left without notes.\\n\\nCalled by the host with the versions \`fetchReleaseNotes\` returned without\\na body, it returns where their notes can be found: sources, each naming\\none of the plugin's notes plugins (see the label in this document's\\ndescription), holding a source in the form that notes plugin documents,\\n& listing the versions it covers, each one of \`versions\` exactly as\\ngiven. A version is in at most one source, & a version no source covers\\nis left without notes. Sources may differ by version, eg: when a\\ndependency moved repositories. The host then calls each source's notes\\nplugin once, with its source & versions.\\n",
      "tags": [
        {
          "$ref": "#/components/tags/Plugin"
        }
      ],
      "paramStructure": "by-name",
      "params": [
        {
          "name": "dependency",
          "description": "A dependency, as \`discoverDeps\` returned it.",
          "required": true,
          "schema": {
            "$ref": "#/components/schemas/Dependency"
          }
        },
        {
          "name": "versions",
          "description": "The versions \`fetchReleaseNotes\` returned without a body.",
          "required": true,
          "schema": {
            "type": "array",
            "minItems": 1,
            "items": {
              "type": "string"
            }
          }
        }
      ],
      "result": {
        "name": "sources",
        "description": "Where the notes of the versions can be found, empty when the plugin doesn't know.",
        "schema": {
          "type": "array",
          "items": {
            "$ref": "#/components/schemas/ReleaseSource"
          }
        }
      },
      "errors": [
        {
          "$ref": "#/components/errors/InvalidConfig"
        },
        {
          "$ref": "#/components/errors/InvalidInput"
        },
        {
          "$ref": "#/components/errors/InvalidWorkspace"
        },
        {
          "$ref": "#/components/errors/NotFound"
        },
        {
          "$ref": "#/components/errors/Http"
        },
        {
          "$ref": "#/components/errors/InvalidResponse"
        },
        {
          "$ref": "#/components/errors/Io"
        },
        {
          "$ref": "#/components/errors/Container"
        },
        {
          "$ref": "#/components/errors/Unsupported"
        },
        {
          "$ref": "#/components/errors/Other"
        }
      ],
      "examples": [
        {
          "name": "resolveSourcesExample",
          "description": "serde's notes are in its GitHub repository.",
          "params": [
            {
              "name": "dependency",
              "value": {
                "name": "serde",
                "registry": null,
                "occurrences": [
                  {
                    "manifestPath": "Cargo.toml",
                    "lockPath": "Cargo.lock",
                    "currentVersion": "1.2.3",
                    "lockedVersion": "1.2.3"
                  }
                ],
                "currentVersion": "1.2.3"
              }
            },
            {
              "name": "versions",
              "value": [
                "1.3.0"
              ]
            }
          ],
          "result": {
            "name": "sources",
            "value": [
              {
                "notes": "github",
                "source": {
                  "repository": "https://github.com/serde-rs/serde",
                  "tagPrefixes": [
                    "serde",
                    ""
                  ]
                },
                "versions": [
                  "1.3.0"
                ]
              }
            ]
          }
        }
      ]
    },
    {
      "name": "applyUpdates",
      "summary": "Updates a dependency in the workspace.",
      "description": "Updates every occurrence of the dependency in the workspace to \`to\`, by\\nediting its manifests & lock files in place. The host then commits\\nwhatever changed.\\n\\nThe plugin is started on a fresh, writable worktree mounted at\\n\`/workspace\`, & given an empty, writable \`/container-init\` dir, scratch\\nspace for files to mount into the tools it runs. This is the only method\\nthat may call \`host.run\`.\\n",
      "tags": [
        {
          "$ref": "#/components/tags/Plugin"
        }
      ],
      "paramStructure": "by-name",
      "params": [
        {
          "name": "dependency",
          "description": "A dependency, as \`discoverDeps\` returned it.",
          "required": true,
          "schema": {
            "$ref": "#/components/schemas/Dependency"
          }
        },
        {
          "name": "to",
          "description": "The version to update to, \`versions.next\` or \`versions.latest\` as \`lookupVersions\` returned them.",
          "required": true,
          "schema": {
            "type": "string"
          }
        }
      ],
      "result": {
        "name": "updated",
        "description": "Always null.",
        "schema": {
          "type": "null"
        }
      },
      "errors": [
        {
          "$ref": "#/components/errors/InvalidConfig"
        },
        {
          "$ref": "#/components/errors/InvalidInput"
        },
        {
          "$ref": "#/components/errors/InvalidWorkspace"
        },
        {
          "$ref": "#/components/errors/NotFound"
        },
        {
          "$ref": "#/components/errors/Http"
        },
        {
          "$ref": "#/components/errors/InvalidResponse"
        },
        {
          "$ref": "#/components/errors/Io"
        },
        {
          "$ref": "#/components/errors/Container"
        },
        {
          "$ref": "#/components/errors/Unsupported"
        },
        {
          "$ref": "#/components/errors/Other"
        }
      ],
      "examples": [
        {
          "name": "applyUpdatesExample",
          "description": "Updates serde to \`1.4.0\`.",
          "params": [
            {
              "name": "dependency",
              "value": {
                "name": "serde",
                "registry": null,
                "occurrences": [
                  {
                    "manifestPath": "Cargo.toml",
                    "lockPath": "Cargo.lock",
                    "currentVersion": "1.2.3",
                    "lockedVersion": "1.2.3"
                  }
                ],
                "currentVersion": "1.2.3"
              }
            },
            {
              "name": "to",
              "value": "1.4.0"
            }
          ],
          "result": {
            "name": "updated",
            "value": null
          }
        }
      ]
    },
    {
      "name": "rpc.discover",
      "summary": "Returns this document.",
      "paramStructure": "by-name",
      "params": [],
      "result": {
        "name": "document",
        "schema": {
          "$ref": "https://raw.githubusercontent.com/brad-jones/doup-openspec/refs/heads/master/projects/doup_openrpc/spec.schema.json"
        }
      },
      "examples": [
        {
          "name": "discover",
          "description": "Returns this document, abbreviated here.",
          "params": [],
          "result": {
            "name": "document",
            "value": {
              "openrpc": "2.0.0-rc1",
              "info": {
                "title": "doup ecosystem plugin",
                "version": "0.1.0"
              },
              "protocol": {
                "transport": "stdio",
                "framing": "content-length",
                "serialization": "json"
              },
              "exports": []
            }
          }
        }
      ]
    }
  ],
  "imports": [
    {
      "name": "host.version",
      "summary": "Returns the host's version.",
      "tags": [
        {
          "$ref": "#/components/tags/Host"
        }
      ],
      "paramStructure": "by-name",
      "params": [],
      "result": {
        "name": "version",
        "description": "The version of the doup host running the plugin.",
        "schema": {
          "type": "string"
        }
      },
      "examples": [
        {
          "name": "hostVersionExample",
          "description": "Asks the host for its version.",
          "params": [],
          "result": {
            "name": "version",
            "value": "1.2.3"
          }
        }
      ]
    },
    {
      "name": "host.log",
      "summary": "Logs one of the plugin's diagnostics through the host.",
      "description": "A notification. A record sent while handling a call carries that call's\\ntrace context in \`_meta\`, so the host logs it within the call's span.\\n",
      "tags": [
        {
          "$ref": "#/components/tags/Host"
        }
      ],
      "paramStructure": "by-name",
      "params": [
        {
          "name": "level",
          "required": true,
          "schema": {
            "enum": [
              "debug",
              "info",
              "warn",
              "error"
            ]
          }
        },
        {
          "name": "message",
          "required": true,
          "schema": {
            "type": "string"
          }
        },
        {
          "name": "attributes",
          "description": "Structured attributes of the log record.",
          "schema": {
            "type": "object"
          }
        }
      ],
      "examples": [
        {
          "name": "hostLogExample",
          "description": "Logs that a manifest couldn't be parsed.",
          "params": [
            {
              "name": "level",
              "value": "warn"
            },
            {
              "name": "message",
              "value": "skipping a manifest that can't be parsed"
            },
            {
              "name": "attributes",
              "value": {
                "manifest": "Cargo.toml"
              }
            }
          ]
        }
      ]
    },
    {
      "name": "host.run",
      "summary": "Runs a tool container to completion.",
      "description": "Runs a short lived tool container, managed by the host, to completion &\\nreturns its output. So a plugin can lean on real tooling, eg: \`cargo\\nupdate\`, rather than re-implementing it. Only a plugin handling\\n\`applyUpdates\` may call it: every other call fails with \`RunNotPermitted\`.\\nA tool still running when that \`applyUpdates\` call ends is killed.\\n\\nThe tool runs as the workspace's owner, so \`HOME\` may not be writable, with\\nno Linux capabilities, & gets three dirs:\\n\\n- \`/workspace\`: the plugin's workspace, writable.\\n- \`/container-init\`: the plugin's \`/container-init\`, read-only. Write\\n  scripts & config there first, so they don't end up in the workspace,\\n  & run scripts through an interpreter, eg: \`sh /container-init/run.sh\`.\\n- \`/container-cache\`: writable & shared by every tool of the plugin, but\\n  not by the plugin itself. Point a tool's cache at it, eg: \`CARGO_HOME\`.\\n  It is only an optimisation: it may be empty at any time, & tools may\\n  use it at once.\\n\\nThe tool runs in the plugin's sandbox, with the plugin's network. Unless\\nthe plugin has none, it reaches everything through the host's proxy, with\\nthe plugin's rules & secrets, so the plugin's placeholders work in the tool\\ntoo. \`HTTP_PROXY\`, \`HTTPS_PROXY\`, \`http_proxy\` & \`https_proxy\` point at it,\\nwith an empty \`NO_PROXY\` & \`no_proxy\`. The proxy intercepts HTTPS with its\\nown CA, at \`/etc/doup/ca.pem\`, which \`SSL_CERT_FILE\`, \`NODE_EXTRA_CA_CERTS\`,\\n\`CURL_CA_BUNDLE\`, \`GIT_SSL_CAINFO\` & \`REQUESTS_CA_BUNDLE\` point at. A\\nrequest's \`env\` can't override them. Point a tool with a setting of its own\\nat the CA too, eg: \`CARGO_HTTP_CAINFO\`. None of this applies when the bot\\nadmin disabled the proxy: the tool then reaches the network directly.\\n",
      "tags": [
        {
          "$ref": "#/components/tags/Host"
        }
      ],
      "paramStructure": "by-name",
      "params": [
        {
          "name": "request",
          "required": true,
          "schema": {
            "$ref": "#/components/schemas/RunRequest"
          }
        }
      ],
      "result": {
        "name": "output",
        "description": "The tool's output, once it exited successfully.",
        "schema": {
          "$ref": "#/components/schemas/RunOutput"
        }
      },
      "errors": [
        {
          "$ref": "#/components/errors/RunNotPermitted"
        },
        {
          "$ref": "#/components/errors/RunInvalidRequest"
        },
        {
          "$ref": "#/components/errors/RunFailed"
        },
        {
          "$ref": "#/components/errors/RunExited"
        }
      ],
      "examples": [
        {
          "name": "hostRunExample",
          "description": "Runs \`cargo update\` for serde.",
          "params": [
            {
              "name": "request",
              "value": {
                "image": "docker.io/library/rust:slim",
                "command": [
                  "cargo",
                  "update",
                  "--package",
                  "serde"
                ],
                "env": {
                  "CARGO_HOME": "/container-cache/cargo"
                }
              }
            }
          ],
          "result": {
            "name": "output",
            "value": {
              "stdout": "",
              "stderr": "    Updating crates.io index\\n    Updating serde v1.2.3 -> v1.4.0\\n"
            }
          }
        }
      ]
    }
  ],
  "components": {
    "schemas": {
      "Dependency": {
        "description": "A dependency of the workspace. It is identified by its name & registry\\ntogether, so the same name from two registries is two dependencies.\\n",
        "type": "object",
        "required": [
          "name",
          "registry",
          "occurrences",
          "currentVersion"
        ],
        "properties": {
          "name": {
            "description": "The name of the dependency, unique within its registry, eg: \`@types/node\`.",
            "type": "string"
          },
          "registry": {
            "description": "The registry the dependency is resolved from, opaque to the host &\\ndefined by the ecosystem, eg: the index URL of an alternate cargo\\nregistry. Null for the ecosystem's default registry.\\n",
            "type": [
              "string",
              "null"
            ]
          },
          "occurrences": {
            "description": "Where the dependency occurs. A dependency may occur many times, eg: a\\nmonorepo with many manifests that all depend on it.\\n",
            "type": "array",
            "items": {
              "$ref": "#/components/schemas/Occurrence"
            }
          },
          "currentVersion": {
            "description": "The canonical current version of the dependency, a plain version\\nwithout constraints, eg: \`1.2.3\`. Usually the lowest locked version\\nof its occurrences, else the lowest declared version. The host only\\nuses it to identify & display the dependency, eg: in a commit\\nmessage \\"bump serde from 1.2.3 to 1.4.0\\".\\n",
            "type": "string"
          }
        }
      },
      "Occurrence": {
        "description": "Where a dependency occurs in the workspace.",
        "type": "object",
        "required": [
          "manifestPath",
          "lockPath",
          "currentVersion",
          "lockedVersion"
        ],
        "properties": {
          "manifestPath": {
            "description": "The manifest's path, relative to the workspace root, eg: \`apps/web/package.json\`.",
            "type": "string"
          },
          "lockPath": {
            "description": "The lock file's path, relative to the workspace root, eg:\\n\`apps/web/package-lock.json\`. Null without one, as not every\\necosystem has lock files.\\n",
            "type": [
              "string",
              "null"
            ]
          },
          "currentVersion": {
            "description": "The version as declared, eg: \`^1.2.3\`. Opaque to the host.",
            "type": "string"
          },
          "lockedVersion": {
            "description": "The version as locked, eg: \`1.2.5\`. Null without a lock file. Opaque to the host.",
            "type": [
              "string",
              "null"
            ]
          }
        }
      },
      "Versions": {
        "description": "A dependency's new versions.",
        "type": "object",
        "required": [
          "next"
        ],
        "properties": {
          "next": {
            "description": "The newest version that still satisfies the constraints the\\nmanifests declare, eg: below \`2.0.0\` when declared as \`^1.2.3\`.\\n",
            "type": "string"
          },
          "latest": {
            "description": "The newest version, whatever the manifests declare. Left out, or\\nnull, when it is \`next\`. When given, the host may open a second pull\\nrequest for it, which maintainers may merge instead.\\n",
            "type": [
              "string",
              "null"
            ]
          }
        }
      },
      "ReleaseNote": {
        "description": "The release notes of one version of a dependency.",
        "type": "object",
        "required": [
          "version",
          "url",
          "body"
        ],
        "properties": {
          "version": {
            "description": "The version the notes are for, eg: \`1.2.3\`, unique within the\\ndependency. Opaque to the host.\\n",
            "type": "string"
          },
          "url": {
            "description": "Where a person can read the notes. When it points at a file holding\\nthe notes of many versions, eg: \`CHANGELOG.md\`, it should link to the\\nversion's own part of it.\\n",
            "type": "string"
          },
          "body": {
            "description": "The notes of this version only, as markdown. Null when the version\\nwas published but the plugin has no notes for it.\\n",
            "type": [
              "string",
              "null"
            ]
          }
        }
      },
      "ReleaseSource": {
        "description": "Where the release notes of some versions of a dependency can be found.",
        "type": "object",
        "required": [
          "notes",
          "source",
          "versions"
        ],
        "properties": {
          "notes": {
            "description": "The notes plugin to read them with, by the \`<name>\` of its\\n\`dev.doup.notes.<name>\` label on the plugin's image.\\n",
            "type": "string",
            "pattern": "^[a-z][a-z0-9-]*$"
          },
          "source": {
            "description": "Where the notes are, in the form the notes plugin documents, eg: a\\nrepository & the prefixes of its tags. Opaque to the host.\\n",
            "type": "object"
          },
          "versions": {
            "description": "The versions this source covers, each one of those \`resolveSources\` was given, exactly as given.",
            "type": "array",
            "minItems": 1,
            "items": {
              "type": "string"
            }
          }
        }
      },
      "RunRequest": {
        "description": "A tool to run through \`host.run\`.",
        "type": "object",
        "required": [
          "image",
          "command"
        ],
        "properties": {
          "image": {
            "description": "The image to run, eg: \`docker.io/library/rust:slim\`. The tag defaults to \`latest\`.",
            "type": "string",
            "minLength": 1
          },
          "entrypoint": {
            "description": "Overrides the image's entrypoint.",
            "type": "array",
            "items": {
              "type": "string"
            }
          },
          "command": {
            "description": "The command to run, as an argument list. There is no implicit shell,\\nuse eg: \`[\\"sh\\", \\"-c\\", \\"...\\"]\` when one is needed.\\n",
            "type": "array",
            "minItems": 1,
            "items": {
              "type": "string"
            }
          },
          "env": {
            "description": "Extra env vars for the command, by name.",
            "type": "object",
            "additionalProperties": {
              "type": "string"
            }
          },
          "workingDir": {
            "description": "The absolute path of the command's working dir, \`/workspace\` by default.",
            "type": "string"
          }
        }
      },
      "RunOutput": {
        "description": "The output of a tool that exited successfully.",
        "type": "object",
        "required": [
          "stdout",
          "stderr"
        ],
        "properties": {
          "stdout": {
            "type": "string"
          },
          "stderr": {
            "type": "string"
          }
        }
      },
      "PluginErrorData": {
        "description": "The data of every error a plugin declares.",
        "type": "object",
        "required": [
          "causes"
        ],
        "properties": {
          "causes": {
            "description": "The messages of the error's causes, outermost first, eg: \`[\\"No such file or directory (os error 2)\\"]\`.",
            "type": "array",
            "items": {
              "type": "string"
            }
          }
        }
      },
      "RunInvalidRequestData": {
        "description": "The data of a \`RunInvalidRequest\` error.",
        "type": "object",
        "required": [
          "problems"
        ],
        "properties": {
          "problems": {
            "description": "What is wrong with the request, eg: \`command is empty\`.",
            "type": "array",
            "items": {
              "type": "string"
            }
          }
        }
      },
      "RunFailedData": {
        "description": "The data of a \`RunFailed\` error.",
        "type": "object",
        "required": [
          "reason"
        ],
        "properties": {
          "reason": {
            "description": "Why the tool couldn't be run, eg: its image couldn't be pulled.",
            "type": "string"
          }
        }
      },
      "RunExitedData": {
        "description": "The data of a \`RunExited\` error.",
        "type": "object",
        "required": [
          "code",
          "stdout",
          "stderr"
        ],
        "properties": {
          "code": {
            "description": "The tool's exit code, null when the container runtime couldn't report one.",
            "type": [
              "integer",
              "null"
            ]
          },
          "stdout": {
            "type": "string"
          },
          "stderr": {
            "description": "The tail of the tool's standard error, its last 4 KiB.",
            "type": "string"
          }
        }
      }
    },
    "errors": {
      "InvalidConfig": {
        "code": -32020,
        "message": "The plugin's config is invalid.",
        "data": {
          "causes": []
        }
      },
      "InvalidInput": {
        "code": -32021,
        "message": "An argument is invalid.",
        "data": {
          "causes": []
        }
      },
      "InvalidWorkspace": {
        "code": -32022,
        "message": "The workspace holds something the plugin can't understand.",
        "data": {
          "causes": []
        }
      },
      "NotFound": {
        "code": -32023,
        "message": "Something the method needed doesn't exist.",
        "data": {
          "causes": []
        }
      },
      "Http": {
        "code": -32024,
        "message": "An HTTP request failed.",
        "data": {
          "causes": []
        }
      },
      "InvalidResponse": {
        "code": -32025,
        "message": "A remote service, or the host, answered with something the plugin can't understand.",
        "data": {
          "causes": []
        }
      },
      "Io": {
        "code": -32026,
        "message": "A file couldn't be read or written.",
        "data": {
          "causes": []
        }
      },
      "Container": {
        "code": -32027,
        "message": "Running a tool through host.run failed.",
        "data": {
          "causes": []
        }
      },
      "Unsupported": {
        "code": -32028,
        "message": "The plugin doesn't implement this optional method.",
        "data": {
          "causes": []
        }
      },
      "Other": {
        "code": -32029,
        "message": "Something else went wrong.",
        "data": {
          "causes": []
        }
      },
      "RunNotPermitted": {
        "code": -32040,
        "message": "Tools may only be run while handling applyUpdates."
      },
      "RunInvalidRequest": {
        "code": -32041,
        "message": "The tool request is invalid.",
        "data": {
          "problems": []
        }
      },
      "RunFailed": {
        "code": -32042,
        "message": "The tool couldn't be run.",
        "data": {
          "reason": ""
        }
      },
      "RunExited": {
        "code": -32043,
        "message": "The tool exited with a non-zero code.",
        "data": {
          "code": null,
          "stdout": "",
          "stderr": ""
        }
      }
    },
    "tags": {
      "Plugin": {
        "name": "plugin",
        "description": "Methods the plugin implements & the host calls."
      },
      "Host": {
        "name": "host",
        "description": "Methods & notifications the host implements & the plugin calls."
      }
    }
  }
}`;
var exportMethods = {
  discoverDeps: {
    name: "discoverDeps",
    kind: "request",
    paramStructure: "by-name",
    params: [],
    result: list(ref(() => $Dependency))
  },
  lookupVersions: {
    name: "lookupVersions",
    kind: "request",
    paramStructure: "by-name",
    params: [{ name: "dependency", type: ref(() => $Dependency), required: true }],
    result: nullable(ref(() => $Versions))
  },
  fetchReleaseNotes: {
    name: "fetchReleaseNotes",
    kind: "request",
    paramStructure: "by-name",
    params: [{ name: "dependency", type: ref(() => $Dependency), required: true }, { name: "to", type: string, required: true }],
    result: list(ref(() => $ReleaseNote))
  },
  resolveSources: {
    name: "resolveSources",
    kind: "request",
    paramStructure: "by-name",
    params: [{ name: "dependency", type: ref(() => $Dependency), required: true }, { name: "versions", type: list(string), required: true }],
    result: list(ref(() => $ReleaseSource))
  },
  applyUpdates: {
    name: "applyUpdates",
    kind: "request",
    paramStructure: "by-name",
    params: [{ name: "dependency", type: ref(() => $Dependency), required: true }, { name: "to", type: string, required: true }]
  }
};
var importMethods = {
  hostVersion: {
    name: "host.version",
    kind: "request",
    paramStructure: "by-name",
    params: [],
    result: string
  },
  hostLog: {
    name: "host.log",
    kind: "notification",
    paramStructure: "by-name",
    params: [{ name: "level", type: ref(() => $HostLogLevel), required: true }, { name: "message", type: string, required: true }, { name: "attributes", type: map(any), required: false }]
  },
  hostRun: {
    name: "host.run",
    kind: "request",
    paramStructure: "by-name",
    params: [{ name: "request", type: ref(() => $RunRequest), required: true }],
    result: ref(() => $RunOutput)
  }
};

class ExportsClient {
  #conn;
  constructor(conn) {
    this.#conn = conn;
  }
  async discoverDeps(options) {
    return await this.#conn.call(exportMethods.discoverDeps, undefined, options);
  }
  async lookupVersions(params, options) {
    return await this.#conn.call(exportMethods.lookupVersions, params, options);
  }
  async fetchReleaseNotes(params, options) {
    return await this.#conn.call(exportMethods.fetchReleaseNotes, params, options);
  }
  async resolveSources(params, options) {
    return await this.#conn.call(exportMethods.resolveSources, params, options);
  }
  async applyUpdates(params, options) {
    await this.#conn.call(exportMethods.applyUpdates, params, options);
  }
  async discover(options) {
    return await this.#conn.call(discoverMethod, undefined, options);
  }
}

class ImportsClient {
  #conn;
  constructor(conn) {
    this.#conn = conn;
  }
  async hostVersion(options) {
    return await this.#conn.call(importMethods.hostVersion, undefined, options);
  }
  hostLog(params, options) {
    return this.#conn.notify(importMethods.hostLog, params, options);
  }
  async hostRun(params, options) {
    return await this.#conn.call(importMethods.hostRun, params, options);
  }
}
function newComponent(stream, makeExports, options = {}) {
  return serve(stream, (conn) => {
    const imports = new ImportsClient(conn);
    const exports = makeExports(imports);
    requireHandlers(exports, ["discoverDeps", "lookupVersions", "fetchReleaseNotes", "resolveSources", "applyUpdates"], "the exports");
    const context = options.context ?? ((call) => call);
    return {
      methods: {
        ["discoverDeps"]: { desc: exportMethods.discoverDeps, handle: (_params, call) => exports.discoverDeps(context(call, imports)) },
        ["lookupVersions"]: { desc: exportMethods.lookupVersions, handle: (params, call) => exports.lookupVersions(params, context(call, imports)) },
        ["fetchReleaseNotes"]: { desc: exportMethods.fetchReleaseNotes, handle: (params, call) => exports.fetchReleaseNotes(params, context(call, imports)) },
        ["resolveSources"]: { desc: exportMethods.resolveSources, handle: (params, call) => exports.resolveSources(params, context(call, imports)) },
        ["applyUpdates"]: { desc: exportMethods.applyUpdates, handle: (params, call) => exports.applyUpdates(params, context(call, imports)) }
      },
      document: documentJSON
    };
  }, options);
}
function newPeer(stream, makeImports, options = {}) {
  return serve(stream, (conn) => {
    const exports = new ExportsClient(conn);
    const imports = makeImports(exports);
    requireHandlers(imports, ["hostVersion", "hostLog", "hostRun"], "the imports");
    const context = options.context ?? ((call) => call);
    return {
      methods: {
        ["host.version"]: { desc: importMethods.hostVersion, handle: (_params, call) => imports.hostVersion(context(call, exports)) },
        ["host.log"]: { desc: importMethods.hostLog, handle: (params, call) => imports.hostLog(params, context(call, exports)) },
        ["host.run"]: { desc: importMethods.hostRun, handle: (params, call) => imports.hostRun(params, context(call, exports)) }
      }
    };
  }, options);
}

// projects/doup_plugin_ts/src/errors.ts
var errorKinds = {
  InvalidConfig: ErrInvalidConfig,
  InvalidInput: ErrInvalidInput,
  InvalidWorkspace: ErrInvalidWorkspace,
  NotFound: ErrNotFound,
  Http: ErrHTTP,
  InvalidResponse: ErrInvalidResponse,
  Io: ErrIo,
  Container: ErrContainer,
  Unsupported: ErrUnsupported,
  Other: ErrOther
};
function pluginError(kind, message, ...causes) {
  return errorKinds[kind].error(message || undefined, { causes: causes.flatMap(causeMessages) });
}
function causeMessages(cause) {
  const out = [];
  let next = cause;
  while (next !== undefined && next !== null) {
    if (typeof next === "string") {
      out.push(next);
      break;
    }
    if (next instanceof Error) {
      out.push(next.message);
      next = next.cause;
      continue;
    }
    out.push(String(next));
    break;
  }
  return out;
}
var invalidConfig = (m, ...c) => pluginError("InvalidConfig", m, ...c);
var invalidInput = (m, ...c) => pluginError("InvalidInput", m, ...c);
var invalidWorkspace = (m, ...c) => pluginError("InvalidWorkspace", m, ...c);
var notFound = (m, ...c) => pluginError("NotFound", m, ...c);
var httpError = (m, ...c) => pluginError("Http", m, ...c);
var invalidResponse = (m, ...c) => pluginError("InvalidResponse", m, ...c);
var ioError = (m, ...c) => pluginError("Io", m, ...c);
var containerError = (m, ...c) => pluginError("Container", m, ...c);
var unsupported = (m, ...c) => pluginError("Unsupported", m, ...c);
var otherError = (m, ...c) => pluginError("Other", m, ...c);
// projects/doup_plugin_ts/gen/notes/bindings.ts
var generatedCodeVersion2 = GeneratedCodeVersion1;
requireVersion(generatedCodeVersion2);
var $ReleaseNote2 = record("ReleaseNote", [
  field("version", string, true),
  field("url", string, true),
  field("body", string, true)
]);
var $PluginErrorData2 = record("PluginErrorData", [
  field("causes", list(string), true)
]);
var $FetchReleaseNotesParams2 = record("FetchReleaseNotesParams", [
  field("source", map(any), true),
  field("versions", list(string), true)
]);
var $HostLogLevel2 = enumOf("HostLogLevel", ["debug", "info", "warn", "error"]);
var $HostLogParams2 = record("HostLogParams", [
  field("level", ref(() => $HostLogLevel2), true),
  field("message", string, true),
  field("attributes", map(any), false)
]);
var ErrInvalidConfig2 = new ErrorDecl(-32020, "The plugin's config is invalid.", JSON.parse('{"causes":[]}'));
var ErrInvalidInput2 = new ErrorDecl(-32021, "An argument is invalid.", JSON.parse('{"causes":[]}'));
var ErrInvalidWorkspace2 = new ErrorDecl(-32022, "The workspace holds something the plugin can't understand.", JSON.parse('{"causes":[]}'));
var ErrNotFound2 = new ErrorDecl(-32023, "Something the method needed doesn't exist.", JSON.parse('{"causes":[]}'));
var ErrHTTP2 = new ErrorDecl(-32024, "An HTTP request failed.", JSON.parse('{"causes":[]}'));
var ErrInvalidResponse2 = new ErrorDecl(-32025, "A remote service, or the host, answered with something the plugin can't understand.", JSON.parse('{"causes":[]}'));
var ErrIo2 = new ErrorDecl(-32026, "A file couldn't be read or written.", JSON.parse('{"causes":[]}'));
var ErrContainer2 = new ErrorDecl(-32027, "Running a tool through host.run failed.", JSON.parse('{"causes":[]}'));
var ErrUnsupported2 = new ErrorDecl(-32028, "The plugin doesn't implement this optional method.", JSON.parse('{"causes":[]}'));
var ErrOther2 = new ErrorDecl(-32029, "Something else went wrong.", JSON.parse('{"causes":[]}'));
var documentJSON2 = `{
  "openrpc": "2.0.0-rc1",
  "info": {
    "title": "doup notes plugin",
    "version": "0.1.0",
    "description": "The interface of a doup notes plugin: a plugin that knows where release\\nnotes are published, eg: a forge's releases & changelogs. It reads the notes\\nof some versions of a source an ecosystem plugin pointed it at.\\n\\nAn ecosystem plugin declares the notes plugins it depends on in its image,\\nas \`dev.doup.notes.<name>\` labels. When the ecosystem has no notes for some\\nversions of a dependency, the host asks it where they can be found\\n(\`resolveSources\`), then calls the notes plugin it names with that source.\\nThe ecosystem never calls a notes plugin itself.\\n\\nThe plugin runs in its own container, started by the doup host without any\\nworkspace. The host calls the plugin's exports & the plugin calls the host's\\nimports, over the container's standard input & output. The plugin writes\\nnothing but messages to its standard output, its diagnostics go to its\\nstandard error, & it exits once its standard input closes.\\n\\nThe plugin is configured by the env vars its container starts with: the\\nconfig of the ecosystem plugin that declared it, one per entry, named after\\nthe entry's key upper-cased, eg: \`github_token\` as \`GITHUB_TOKEN\`. A string\\nis given as is, a number as its decimal digits & a boolean as \`true\` or\\n\`false\`. The config has the repo config's shared config merged in & the\\ncontainer has the usual env vars too, so a plugin ignores any var it doesn't\\nknow. A plugin that can't use its config either writes why to its standard\\nerror & exits non-zero, or fails its calls with an \`InvalidConfig\` error. It\\nhas the ecosystem's secrets & network too.\\n\\nEvery error a plugin declares carries \`data: { causes: [string] }\`, the\\nmessages of the error's causes, outermost first. Its own message only\\ndescribes its own context, eg: \\"failed to list the releases\\".\\n",
    "license": {
      "name": "MIT",
      "url": "https://opensource.org/license/mit"
    }
  },
  "protocol": {
    "transport": "stdio",
    "framing": "content-length",
    "serialization": "json"
  },
  "exports": [
    {
      "name": "fetchReleaseNotes",
      "summary": "Fetches the release notes of some versions of a source.",
      "description": "Returns a note for each of \`versions\` the plugin finds notes for, at\\n\`source\`. A version it finds no notes for is left out, not failed. A\\nrequest that fails for any other reason than the notes being absent, eg:\\na rate limit, fails the call with \`Http\`, & a malformed answer from a\\nservice with \`InvalidResponse\`. A source the plugin can't use fails with\\n\`InvalidInput\`, saying what is wrong.\\n",
      "tags": [
        {
          "$ref": "#/components/tags/Plugin"
        }
      ],
      "paramStructure": "by-name",
      "params": [
        {
          "name": "source",
          "description": "Where the notes are, as an ecosystem plugin's \`resolveSources\`\\nreturned it, in the form this plugin documents, eg: a repository, a\\ndirectory within it & the prefixes of its tags.\\n",
          "required": true,
          "schema": {
            "type": "object"
          }
        },
        {
          "name": "versions",
          "description": "The versions to fetch the notes of, eg: \`1.3.0\`.",
          "required": true,
          "schema": {
            "type": "array",
            "minItems": 1,
            "items": {
              "type": "string"
            }
          }
        }
      ],
      "result": {
        "name": "releaseNotes",
        "description": "A note per version found.",
        "schema": {
          "type": "array",
          "items": {
            "$ref": "#/components/schemas/ReleaseNote"
          }
        }
      },
      "errors": [
        {
          "$ref": "#/components/errors/InvalidConfig"
        },
        {
          "$ref": "#/components/errors/InvalidInput"
        },
        {
          "$ref": "#/components/errors/InvalidWorkspace"
        },
        {
          "$ref": "#/components/errors/NotFound"
        },
        {
          "$ref": "#/components/errors/Http"
        },
        {
          "$ref": "#/components/errors/InvalidResponse"
        },
        {
          "$ref": "#/components/errors/Io"
        },
        {
          "$ref": "#/components/errors/Container"
        },
        {
          "$ref": "#/components/errors/Unsupported"
        },
        {
          "$ref": "#/components/errors/Other"
        }
      ],
      "examples": [
        {
          "name": "fetchReleaseNotesExample",
          "description": "Notes for \`1.3.0\` of serde, but none published for \`1.4.0\`.",
          "params": [
            {
              "name": "source",
              "value": {
                "repository": "https://github.com/serde-rs/serde",
                "tagPrefixes": [
                  "serde",
                  ""
                ]
              }
            },
            {
              "name": "versions",
              "value": [
                "1.3.0",
                "1.4.0"
              ]
            }
          ],
          "result": {
            "name": "releaseNotes",
            "value": [
              {
                "version": "1.3.0",
                "url": "https://github.com/serde-rs/serde/releases/tag/v1.3.0",
                "body": "- Added \`#[serde(flatten)]\` to enums."
              }
            ]
          }
        }
      ]
    },
    {
      "name": "rpc.discover",
      "summary": "Returns this document.",
      "paramStructure": "by-name",
      "params": [],
      "result": {
        "name": "document",
        "schema": {
          "$ref": "https://raw.githubusercontent.com/brad-jones/doup-openspec/refs/heads/master/projects/doup_openrpc/spec.schema.json"
        }
      },
      "examples": [
        {
          "name": "discover",
          "description": "Returns this document, abbreviated here.",
          "params": [],
          "result": {
            "name": "document",
            "value": {
              "openrpc": "2.0.0-rc1",
              "info": {
                "title": "doup notes plugin",
                "version": "0.1.0"
              },
              "protocol": {
                "transport": "stdio",
                "framing": "content-length",
                "serialization": "json"
              },
              "exports": []
            }
          }
        }
      ]
    }
  ],
  "imports": [
    {
      "name": "host.version",
      "summary": "Returns the host's version.",
      "tags": [
        {
          "$ref": "#/components/tags/Host"
        }
      ],
      "paramStructure": "by-name",
      "params": [],
      "result": {
        "name": "version",
        "description": "The version of the doup host running the plugin.",
        "schema": {
          "type": "string"
        }
      },
      "examples": [
        {
          "name": "hostVersionExample",
          "description": "Asks the host for its version.",
          "params": [],
          "result": {
            "name": "version",
            "value": "1.2.3"
          }
        }
      ]
    },
    {
      "name": "host.log",
      "summary": "Logs one of the plugin's diagnostics through the host.",
      "description": "A notification. A record sent while handling a call carries that call's\\ntrace context in \`_meta\`, so the host logs it within the call's span.\\n",
      "tags": [
        {
          "$ref": "#/components/tags/Host"
        }
      ],
      "paramStructure": "by-name",
      "params": [
        {
          "name": "level",
          "required": true,
          "schema": {
            "enum": [
              "debug",
              "info",
              "warn",
              "error"
            ]
          }
        },
        {
          "name": "message",
          "required": true,
          "schema": {
            "type": "string"
          }
        },
        {
          "name": "attributes",
          "description": "Structured attributes of the log record.",
          "schema": {
            "type": "object"
          }
        }
      ],
      "examples": [
        {
          "name": "hostLogExample",
          "description": "Logs that a manifest couldn't be parsed.",
          "params": [
            {
              "name": "level",
              "value": "warn"
            },
            {
              "name": "message",
              "value": "skipping a manifest that can't be parsed"
            },
            {
              "name": "attributes",
              "value": {
                "manifest": "Cargo.toml"
              }
            }
          ]
        }
      ]
    }
  ],
  "components": {
    "schemas": {
      "ReleaseNote": {
        "description": "The release notes of one version.",
        "type": "object",
        "required": [
          "version",
          "url",
          "body"
        ],
        "properties": {
          "version": {
            "description": "The version the notes are for, exactly as it was given in \`versions\`.",
            "type": "string"
          },
          "url": {
            "description": "Where a person can read the notes. When it points at a file holding\\nthe notes of many versions, eg: \`CHANGELOG.md\`, it should link to the\\nversion's own part of it.\\n",
            "type": "string"
          },
          "body": {
            "description": "The notes of this version only, as markdown.",
            "type": "string"
          }
        }
      },
      "PluginErrorData": {
        "description": "The data of every error a plugin declares.",
        "type": "object",
        "required": [
          "causes"
        ],
        "properties": {
          "causes": {
            "description": "The messages of the error's causes, outermost first, eg: \`[\\"No such file or directory (os error 2)\\"]\`.",
            "type": "array",
            "items": {
              "type": "string"
            }
          }
        }
      }
    },
    "errors": {
      "InvalidConfig": {
        "code": -32020,
        "message": "The plugin's config is invalid.",
        "data": {
          "causes": []
        }
      },
      "InvalidInput": {
        "code": -32021,
        "message": "An argument is invalid.",
        "data": {
          "causes": []
        }
      },
      "InvalidWorkspace": {
        "code": -32022,
        "message": "The workspace holds something the plugin can't understand.",
        "data": {
          "causes": []
        }
      },
      "NotFound": {
        "code": -32023,
        "message": "Something the method needed doesn't exist.",
        "data": {
          "causes": []
        }
      },
      "Http": {
        "code": -32024,
        "message": "An HTTP request failed.",
        "data": {
          "causes": []
        }
      },
      "InvalidResponse": {
        "code": -32025,
        "message": "A remote service, or the host, answered with something the plugin can't understand.",
        "data": {
          "causes": []
        }
      },
      "Io": {
        "code": -32026,
        "message": "A file couldn't be read or written.",
        "data": {
          "causes": []
        }
      },
      "Container": {
        "code": -32027,
        "message": "Running a tool through host.run failed.",
        "data": {
          "causes": []
        }
      },
      "Unsupported": {
        "code": -32028,
        "message": "The plugin doesn't implement this optional method.",
        "data": {
          "causes": []
        }
      },
      "Other": {
        "code": -32029,
        "message": "Something else went wrong.",
        "data": {
          "causes": []
        }
      }
    },
    "tags": {
      "Plugin": {
        "name": "plugin",
        "description": "Methods the plugin implements & the host calls."
      },
      "Host": {
        "name": "host",
        "description": "Methods & notifications the host implements & the plugin calls."
      }
    }
  }
}`;
var exportMethods2 = {
  fetchReleaseNotes: {
    name: "fetchReleaseNotes",
    kind: "request",
    paramStructure: "by-name",
    params: [{ name: "source", type: map(any), required: true }, { name: "versions", type: list(string), required: true }],
    result: list(ref(() => $ReleaseNote2))
  }
};
var importMethods2 = {
  hostVersion: {
    name: "host.version",
    kind: "request",
    paramStructure: "by-name",
    params: [],
    result: string
  },
  hostLog: {
    name: "host.log",
    kind: "notification",
    paramStructure: "by-name",
    params: [{ name: "level", type: ref(() => $HostLogLevel2), required: true }, { name: "message", type: string, required: true }, { name: "attributes", type: map(any), required: false }]
  }
};

class ExportsClient2 {
  #conn;
  constructor(conn) {
    this.#conn = conn;
  }
  async fetchReleaseNotes(params, options) {
    return await this.#conn.call(exportMethods2.fetchReleaseNotes, params, options);
  }
  async discover(options) {
    return await this.#conn.call(discoverMethod, undefined, options);
  }
}

class ImportsClient2 {
  #conn;
  constructor(conn) {
    this.#conn = conn;
  }
  async hostVersion(options) {
    return await this.#conn.call(importMethods2.hostVersion, undefined, options);
  }
  hostLog(params, options) {
    return this.#conn.notify(importMethods2.hostLog, params, options);
  }
}
function newComponent2(stream, makeExports, options = {}) {
  return serve(stream, (conn) => {
    const imports = new ImportsClient2(conn);
    const exports = makeExports(imports);
    requireHandlers(exports, ["fetchReleaseNotes"], "the exports");
    const context = options.context ?? ((call) => call);
    return {
      methods: {
        ["fetchReleaseNotes"]: { desc: exportMethods2.fetchReleaseNotes, handle: (params, call) => exports.fetchReleaseNotes(params, context(call, imports)) }
      },
      document: documentJSON2
    };
  }, options);
}
function newPeer2(stream, makeImports, options = {}) {
  return serve(stream, (conn) => {
    const exports = new ExportsClient2(conn);
    const imports = makeImports(exports);
    requireHandlers(imports, ["hostVersion", "hostLog"], "the imports");
    const context = options.context ?? ((call) => call);
    return {
      methods: {
        ["host.version"]: { desc: importMethods2.hostVersion, handle: (_params, call) => imports.hostVersion(context(call, exports)) },
        ["host.log"]: { desc: importMethods2.hostLog, handle: (params, call) => imports.hostLog(params, context(call, exports)) }
      }
    };
  }, options);
}

// projects/doup_plugin_ts/gen/platform/bindings.ts
var generatedCodeVersion3 = GeneratedCodeVersion1;
requireVersion(generatedCodeVersion3);
var $PullRequest = record("PullRequest", [
  field("number", integer, true),
  field("url", string, true),
  field("headBranch", string, true),
  field("baseBranch", string, true),
  field("version", string, true),
  field("fingerprint", string, true)
]);
var $PullRequestContent = record("PullRequestContent", [
  field("baseBranch", string, true),
  field("title", string, true),
  field("body", string, true),
  field("version", string, true),
  field("fingerprint", string, true)
]);
var $RemoteBranches = record("RemoteBranches", [
  field("defaultBranch", string, true),
  field("defaultTip", string, true),
  field("branches", list(ref(() => $RemoteBranch)), true)
]);
var $RemoteBranch = record("RemoteBranch", [
  field("name", string, true),
  field("tip", string, true),
  field("comparison", nullable(ref(() => $BranchComparison)), true)
]);
var $BranchComparison = record("BranchComparison", [
  field("authors", list(string), true),
  field("behind", boolean, true)
]);
var $PluginErrorData3 = record("PluginErrorData", [
  field("causes", list(string), true)
]);
var $CreatePrParams = record("CreatePrParams", [
  field("headBranch", string, true),
  field("content", ref(() => $PullRequestContent), true)
]);
var $UpdatePrParams = record("UpdatePrParams", [
  field("number", integer, true),
  field("content", ref(() => $PullRequestContent), true)
]);
var $ClosePrParams = record("ClosePrParams", [
  field("number", integer, true),
  field("comment", nullable(string), true)
]);
var $ListOpenPrsParams = record("ListOpenPrsParams", [
  field("headBranchPrefix", string, true)
]);
var $ListClosedPrsParams = record("ListClosedPrsParams", [
  field("headBranches", list(string), true)
]);
var $ListNewPrsParams = record("ListNewPrsParams", [
  field("headBranchPrefix", string, true),
  field("since", string, true)
]);
var $InspectBranchesParams = record("InspectBranchesParams", [
  field("headBranchPrefix", string, true)
]);
var $HostLogLevel3 = enumOf("HostLogLevel", ["debug", "info", "warn", "error"]);
var $HostLogParams3 = record("HostLogParams", [
  field("level", ref(() => $HostLogLevel3), true),
  field("message", string, true),
  field("attributes", map(any), false)
]);
var ErrInvalidConfig3 = new ErrorDecl(-32020, "The plugin's config is invalid.", JSON.parse('{"causes":[]}'));
var ErrInvalidInput3 = new ErrorDecl(-32021, "An argument is invalid.", JSON.parse('{"causes":[]}'));
var ErrInvalidWorkspace3 = new ErrorDecl(-32022, "The workspace holds something the plugin can't understand.", JSON.parse('{"causes":[]}'));
var ErrNotFound3 = new ErrorDecl(-32023, "Something the method needed doesn't exist.", JSON.parse('{"causes":[]}'));
var ErrHTTP3 = new ErrorDecl(-32024, "An HTTP request failed.", JSON.parse('{"causes":[]}'));
var ErrInvalidResponse3 = new ErrorDecl(-32025, "A remote service, or the host, answered with something the plugin can't understand.", JSON.parse('{"causes":[]}'));
var ErrIo3 = new ErrorDecl(-32026, "A file couldn't be read or written.", JSON.parse('{"causes":[]}'));
var ErrContainer3 = new ErrorDecl(-32027, "Running a tool through host.run failed.", JSON.parse('{"causes":[]}'));
var ErrUnsupported3 = new ErrorDecl(-32028, "The plugin doesn't implement this optional method.", JSON.parse('{"causes":[]}'));
var ErrOther3 = new ErrorDecl(-32029, "Something else went wrong.", JSON.parse('{"causes":[]}'));
var documentJSON3 = `{
  "openrpc": "2.0.0-rc1",
  "info": {
    "title": "doup platform plugin",
    "version": "0.1.0",
    "description": "The interface of a doup platform plugin: a plugin that knows a hosting\\nplatform, eg: GitHub. It manages doup's pull requests & reports on doup's\\nbranches.\\n\\nThe plugin runs in its own container, started by the doup host without any\\nworkspace. The host calls the plugin's exports & the plugin calls the host's\\nimports, over the container's standard input & output. The plugin writes\\nnothing but messages to its standard output, its diagnostics go to its\\nstandard error, & it exits once its standard input closes.\\n\\nThe plugin is configured by the env vars its container starts with, one per\\nentry of its config, named after the entry's key upper-cased, eg:\\n\`github_token\` as \`GITHUB_TOKEN\`. A string is given as is, a number as its\\ndecimal digits & a boolean as \`true\` or \`false\`. The config has the repo\\nconfig's shared config merged in & the container has the usual env vars too,\\nso a plugin ignores any var it doesn't know. A plugin that can't use its\\nconfig either writes why to its standard error & exits non-zero, or fails\\nits calls with an \`InvalidConfig\` error.\\n\\nEvery error a plugin declares carries \`data: { causes: [string] }\`, the\\nmessages of the error's causes, outermost first. Its own message only\\ndescribes its own context, eg: \\"failed to create the pull request\\".\\n\\nA pull request carries doup's version & fingerprint, which the platform\\nencodes as it sees fit, eg: in the title or a hidden comment, so that every\\nmethod returns them as they were last given.\\n",
    "license": {
      "name": "MIT",
      "url": "https://opensource.org/license/mit"
    }
  },
  "protocol": {
    "transport": "stdio",
    "framing": "content-length",
    "serialization": "json"
  },
  "exports": [
    {
      "name": "createPr",
      "summary": "Opens a pull request.",
      "description": "Opens a pull request from \`headBranch\`, which has already been pushed, with \`content\`.",
      "tags": [
        {
          "$ref": "#/components/tags/Plugin"
        }
      ],
      "paramStructure": "by-name",
      "params": [
        {
          "name": "headBranch",
          "description": "The branch to open the pull request from, eg: \`doup/cargo/serde\`.",
          "required": true,
          "schema": {
            "type": "string"
          }
        },
        {
          "name": "content",
          "required": true,
          "schema": {
            "$ref": "#/components/schemas/PullRequestContent"
          }
        }
      ],
      "result": {
        "name": "pullRequest",
        "description": "The pull request, as opened.",
        "schema": {
          "$ref": "#/components/schemas/PullRequest"
        }
      },
      "errors": [
        {
          "$ref": "#/components/errors/InvalidConfig"
        },
        {
          "$ref": "#/components/errors/InvalidInput"
        },
        {
          "$ref": "#/components/errors/InvalidWorkspace"
        },
        {
          "$ref": "#/components/errors/NotFound"
        },
        {
          "$ref": "#/components/errors/Http"
        },
        {
          "$ref": "#/components/errors/InvalidResponse"
        },
        {
          "$ref": "#/components/errors/Io"
        },
        {
          "$ref": "#/components/errors/Container"
        },
        {
          "$ref": "#/components/errors/Unsupported"
        },
        {
          "$ref": "#/components/errors/Other"
        }
      ],
      "examples": [
        {
          "name": "createPrExample",
          "description": "Opens a pull request updating serde to \`1.4.0\`.",
          "params": [
            {
              "name": "headBranch",
              "value": "doup/cargo/serde"
            },
            {
              "name": "content",
              "value": {
                "baseBranch": "main",
                "title": "chore(deps): bump serde from 1.2.3 to 1.4.0",
                "body": "Bumps serde from 1.2.3 to 1.4.0.",
                "version": "1.4.0",
                "fingerprint": "abc123"
              }
            }
          ],
          "result": {
            "name": "pullRequest",
            "value": {
              "number": 12,
              "url": "https://github.com/acme/app/pull/12",
              "headBranch": "doup/cargo/serde",
              "baseBranch": "main",
              "version": "1.4.0",
              "fingerprint": "abc123"
            }
          }
        }
      ]
    },
    {
      "name": "updatePr",
      "summary": "Updates an open pull request.",
      "description": "Replaces the base branch, title, body, version & fingerprint of the open\\npull request \`number\` with \`content\`. Its head branch can't change: push to\\nit instead.\\n",
      "tags": [
        {
          "$ref": "#/components/tags/Plugin"
        }
      ],
      "paramStructure": "by-name",
      "params": [
        {
          "name": "number",
          "description": "The pull request's number.",
          "required": true,
          "schema": {
            "type": "integer"
          }
        },
        {
          "name": "content",
          "required": true,
          "schema": {
            "$ref": "#/components/schemas/PullRequestContent"
          }
        }
      ],
      "result": {
        "name": "pullRequest",
        "description": "The pull request, as updated.",
        "schema": {
          "$ref": "#/components/schemas/PullRequest"
        }
      },
      "errors": [
        {
          "$ref": "#/components/errors/InvalidConfig"
        },
        {
          "$ref": "#/components/errors/InvalidInput"
        },
        {
          "$ref": "#/components/errors/InvalidWorkspace"
        },
        {
          "$ref": "#/components/errors/NotFound"
        },
        {
          "$ref": "#/components/errors/Http"
        },
        {
          "$ref": "#/components/errors/InvalidResponse"
        },
        {
          "$ref": "#/components/errors/Io"
        },
        {
          "$ref": "#/components/errors/Container"
        },
        {
          "$ref": "#/components/errors/Unsupported"
        },
        {
          "$ref": "#/components/errors/Other"
        }
      ],
      "examples": [
        {
          "name": "updatePrExample",
          "description": "Retitles a pull request for serde \`1.5.0\`.",
          "params": [
            {
              "name": "number",
              "value": 12
            },
            {
              "name": "content",
              "value": {
                "baseBranch": "main",
                "title": "chore(deps): bump serde from 1.2.3 to 1.5.0",
                "body": "Bumps serde from 1.2.3 to 1.5.0.",
                "version": "1.5.0",
                "fingerprint": "def456"
              }
            }
          ],
          "result": {
            "name": "pullRequest",
            "value": {
              "number": 12,
              "url": "https://github.com/acme/app/pull/12",
              "headBranch": "doup/cargo/serde",
              "baseBranch": "main",
              "version": "1.5.0",
              "fingerprint": "def456"
            }
          }
        }
      ]
    },
    {
      "name": "closePr",
      "summary": "Closes a pull request without merging it.",
      "description": "Closes the pull request \`number\` without merging it, & returns it as it is\\nonce closed. Closing a closed pull request isn't an error. When \`comment\` is\\ngiven & isn't blank, it is posted first, as markdown, to say why. When it\\ncan't be posted, the pull request is left open & the call fails.\\n",
      "tags": [
        {
          "$ref": "#/components/tags/Plugin"
        }
      ],
      "paramStructure": "by-name",
      "params": [
        {
          "name": "number",
          "description": "The pull request's number.",
          "required": true,
          "schema": {
            "type": "integer"
          }
        },
        {
          "name": "comment",
          "description": "A comment to post before closing, or null for none.",
          "required": true,
          "schema": {
            "type": [
              "string",
              "null"
            ]
          }
        }
      ],
      "result": {
        "name": "pullRequest",
        "description": "The pull request, as closed.",
        "schema": {
          "$ref": "#/components/schemas/PullRequest"
        }
      },
      "errors": [
        {
          "$ref": "#/components/errors/InvalidConfig"
        },
        {
          "$ref": "#/components/errors/InvalidInput"
        },
        {
          "$ref": "#/components/errors/InvalidWorkspace"
        },
        {
          "$ref": "#/components/errors/NotFound"
        },
        {
          "$ref": "#/components/errors/Http"
        },
        {
          "$ref": "#/components/errors/InvalidResponse"
        },
        {
          "$ref": "#/components/errors/Io"
        },
        {
          "$ref": "#/components/errors/Container"
        },
        {
          "$ref": "#/components/errors/Unsupported"
        },
        {
          "$ref": "#/components/errors/Other"
        }
      ],
      "examples": [
        {
          "name": "closePrExample",
          "description": "Closes a superseded pull request.",
          "params": [
            {
              "name": "number",
              "value": 12
            },
            {
              "name": "comment",
              "value": "Superseded by #13"
            }
          ],
          "result": {
            "name": "pullRequest",
            "value": {
              "number": 12,
              "url": "https://github.com/acme/app/pull/12",
              "headBranch": "doup/cargo/serde",
              "baseBranch": "main",
              "version": "1.4.0",
              "fingerprint": "abc123"
            }
          }
        }
      ]
    },
    {
      "name": "listOpenPrs",
      "summary": "Lists open pull requests by head branch prefix.",
      "description": "Returns every open pull request whose head branch starts with \`headBranchPrefix\`.",
      "tags": [
        {
          "$ref": "#/components/tags/Plugin"
        }
      ],
      "paramStructure": "by-name",
      "params": [
        {
          "name": "headBranchPrefix",
          "description": "The prefix, eg: \`doup/\`.",
          "required": true,
          "schema": {
            "type": "string"
          }
        }
      ],
      "result": {
        "name": "pullRequests",
        "schema": {
          "type": "array",
          "items": {
            "$ref": "#/components/schemas/PullRequest"
          }
        }
      },
      "errors": [
        {
          "$ref": "#/components/errors/InvalidConfig"
        },
        {
          "$ref": "#/components/errors/InvalidInput"
        },
        {
          "$ref": "#/components/errors/InvalidWorkspace"
        },
        {
          "$ref": "#/components/errors/NotFound"
        },
        {
          "$ref": "#/components/errors/Http"
        },
        {
          "$ref": "#/components/errors/InvalidResponse"
        },
        {
          "$ref": "#/components/errors/Io"
        },
        {
          "$ref": "#/components/errors/Container"
        },
        {
          "$ref": "#/components/errors/Unsupported"
        },
        {
          "$ref": "#/components/errors/Other"
        }
      ],
      "examples": [
        {
          "name": "listOpenPrsExample",
          "description": "Lists doup's open pull requests.",
          "params": [
            {
              "name": "headBranchPrefix",
              "value": "doup/"
            }
          ],
          "result": {
            "name": "pullRequests",
            "value": [
              {
                "number": 12,
                "url": "https://github.com/acme/app/pull/12",
                "headBranch": "doup/cargo/serde",
                "baseBranch": "main",
                "version": "1.4.0",
                "fingerprint": "abc123"
              }
            ]
          }
        }
      ]
    },
    {
      "name": "listClosedPrs",
      "summary": "Lists pull requests closed without being merged, by head branch.",
      "description": "Returns every pull request closed without being merged whose head branch\\nis exactly one of \`headBranches\`. A merged pull request isn't returned.\\n",
      "tags": [
        {
          "$ref": "#/components/tags/Plugin"
        }
      ],
      "paramStructure": "by-name",
      "params": [
        {
          "name": "headBranches",
          "description": "The head branches, eg: \`[\\"doup/cargo/serde\\"]\`.",
          "required": true,
          "schema": {
            "type": "array",
            "items": {
              "type": "string"
            }
          }
        }
      ],
      "result": {
        "name": "pullRequests",
        "schema": {
          "type": "array",
          "items": {
            "$ref": "#/components/schemas/PullRequest"
          }
        }
      },
      "errors": [
        {
          "$ref": "#/components/errors/InvalidConfig"
        },
        {
          "$ref": "#/components/errors/InvalidInput"
        },
        {
          "$ref": "#/components/errors/InvalidWorkspace"
        },
        {
          "$ref": "#/components/errors/NotFound"
        },
        {
          "$ref": "#/components/errors/Http"
        },
        {
          "$ref": "#/components/errors/InvalidResponse"
        },
        {
          "$ref": "#/components/errors/Io"
        },
        {
          "$ref": "#/components/errors/Container"
        },
        {
          "$ref": "#/components/errors/Unsupported"
        },
        {
          "$ref": "#/components/errors/Other"
        }
      ],
      "examples": [
        {
          "name": "listClosedPrsExample",
          "description": "Lists the closed pull requests of one branch.",
          "params": [
            {
              "name": "headBranches",
              "value": [
                "doup/cargo/serde"
              ]
            }
          ],
          "result": {
            "name": "pullRequests",
            "value": [
              {
                "number": 9,
                "url": "https://github.com/acme/app/pull/9",
                "headBranch": "doup/cargo/serde",
                "baseBranch": "main",
                "version": "1.3.0",
                "fingerprint": ""
              }
            ]
          }
        }
      ]
    },
    {
      "name": "listNewPrs",
      "summary": "Lists pull requests created since a time, by head branch prefix.",
      "description": "Returns every pull request, open, closed or merged, whose head branch\\nstarts with \`headBranchPrefix\` & that was created at or after \`since\`.\\ndoup counts them to keep within a repo's limit on new pull requests per\\nhour, so it must not leave out a merged or closed one. A \`since\` that\\nisn't an RFC 3339 time fails with \`InvalidInput\`.\\n",
      "tags": [
        {
          "$ref": "#/components/tags/Plugin"
        }
      ],
      "paramStructure": "by-name",
      "params": [
        {
          "name": "headBranchPrefix",
          "description": "The prefix, eg: \`doup/\`.",
          "required": true,
          "schema": {
            "type": "string"
          }
        },
        {
          "name": "since",
          "description": "The earliest creation time to return, in RFC 3339 form, eg: \`2026-12-24T10:00:00Z\`.",
          "required": true,
          "schema": {
            "type": "string"
          }
        }
      ],
      "result": {
        "name": "pullRequests",
        "schema": {
          "type": "array",
          "items": {
            "$ref": "#/components/schemas/PullRequest"
          }
        }
      },
      "errors": [
        {
          "$ref": "#/components/errors/InvalidConfig"
        },
        {
          "$ref": "#/components/errors/InvalidInput"
        },
        {
          "$ref": "#/components/errors/InvalidWorkspace"
        },
        {
          "$ref": "#/components/errors/NotFound"
        },
        {
          "$ref": "#/components/errors/Http"
        },
        {
          "$ref": "#/components/errors/InvalidResponse"
        },
        {
          "$ref": "#/components/errors/Io"
        },
        {
          "$ref": "#/components/errors/Container"
        },
        {
          "$ref": "#/components/errors/Unsupported"
        },
        {
          "$ref": "#/components/errors/Other"
        }
      ],
      "examples": [
        {
          "name": "listNewPrsExample",
          "description": "Lists the pull requests doup created this hour, one since merged.",
          "params": [
            {
              "name": "headBranchPrefix",
              "value": "doup/"
            },
            {
              "name": "since",
              "value": "2026-12-24T10:00:00Z"
            }
          ],
          "result": {
            "name": "pullRequests",
            "value": [
              {
                "number": 14,
                "url": "https://github.com/acme/app/pull/14",
                "headBranch": "doup/cargo/tokio",
                "baseBranch": "main",
                "version": "1.40.0",
                "fingerprint": "abc123"
              }
            ]
          }
        }
      ]
    },
    {
      "name": "inspectBranches",
      "summary": "Inspects branches by prefix. Optional.",
      "description": "Optional: a plugin that doesn't implement it fails with \`Unsupported\`, &\\nthe host inspects the branches with git instead, which is far slower.\\n\\nReturns the default branch & its tip, & every branch whose name starts\\nwith \`headBranchPrefix\`, with its tip & how it compares to the default\\nbranch. doup uses this to decide whether a branch is safe to rebuild or\\ndelete, so it must be accurate, see \`BranchComparison\`. A branch deleted\\nwhile it is being inspected may be left out.\\n",
      "tags": [
        {
          "$ref": "#/components/tags/Plugin"
        }
      ],
      "paramStructure": "by-name",
      "params": [
        {
          "name": "headBranchPrefix",
          "description": "The prefix, eg: \`doup/\`.",
          "required": true,
          "schema": {
            "type": "string"
          }
        }
      ],
      "result": {
        "name": "branches",
        "schema": {
          "$ref": "#/components/schemas/RemoteBranches"
        }
      },
      "errors": [
        {
          "$ref": "#/components/errors/InvalidConfig"
        },
        {
          "$ref": "#/components/errors/InvalidInput"
        },
        {
          "$ref": "#/components/errors/InvalidWorkspace"
        },
        {
          "$ref": "#/components/errors/NotFound"
        },
        {
          "$ref": "#/components/errors/Http"
        },
        {
          "$ref": "#/components/errors/InvalidResponse"
        },
        {
          "$ref": "#/components/errors/Io"
        },
        {
          "$ref": "#/components/errors/Container"
        },
        {
          "$ref": "#/components/errors/Unsupported"
        },
        {
          "$ref": "#/components/errors/Other"
        }
      ],
      "examples": [
        {
          "name": "inspectBranchesExample",
          "description": "One of doup's branches, behind the default branch.",
          "params": [
            {
              "name": "headBranchPrefix",
              "value": "doup/"
            }
          ],
          "result": {
            "name": "branches",
            "value": {
              "defaultBranch": "main",
              "defaultTip": "4b825dc642cb6eb9a060e54bf8d69288fbee4904",
              "branches": [
                {
                  "name": "doup/cargo/serde",
                  "tip": "9a4f1e1f2d1c0b6c5a7e3d2b8c9f0a1b2c3d4e5f",
                  "comparison": {
                    "authors": [
                      "bot@doup.dev"
                    ],
                    "behind": true
                  }
                }
              ]
            }
          }
        }
      ]
    },
    {
      "name": "rpc.discover",
      "summary": "Returns this document.",
      "paramStructure": "by-name",
      "params": [],
      "result": {
        "name": "document",
        "schema": {
          "$ref": "https://raw.githubusercontent.com/brad-jones/doup-openspec/refs/heads/master/projects/doup_openrpc/spec.schema.json"
        }
      },
      "examples": [
        {
          "name": "discover",
          "description": "Returns this document, abbreviated here.",
          "params": [],
          "result": {
            "name": "document",
            "value": {
              "openrpc": "2.0.0-rc1",
              "info": {
                "title": "doup platform plugin",
                "version": "0.1.0"
              },
              "protocol": {
                "transport": "stdio",
                "framing": "content-length",
                "serialization": "json"
              },
              "exports": []
            }
          }
        }
      ]
    }
  ],
  "imports": [
    {
      "name": "host.version",
      "summary": "Returns the host's version.",
      "tags": [
        {
          "$ref": "#/components/tags/Host"
        }
      ],
      "paramStructure": "by-name",
      "params": [],
      "result": {
        "name": "version",
        "description": "The version of the doup host running the plugin.",
        "schema": {
          "type": "string"
        }
      },
      "examples": [
        {
          "name": "hostVersionExample",
          "description": "Asks the host for its version.",
          "params": [],
          "result": {
            "name": "version",
            "value": "1.2.3"
          }
        }
      ]
    },
    {
      "name": "host.log",
      "summary": "Logs one of the plugin's diagnostics through the host.",
      "description": "A notification. A record sent while handling a call carries that call's\\ntrace context in \`_meta\`, so the host logs it within the call's span.\\n",
      "tags": [
        {
          "$ref": "#/components/tags/Host"
        }
      ],
      "paramStructure": "by-name",
      "params": [
        {
          "name": "level",
          "required": true,
          "schema": {
            "enum": [
              "debug",
              "info",
              "warn",
              "error"
            ]
          }
        },
        {
          "name": "message",
          "required": true,
          "schema": {
            "type": "string"
          }
        },
        {
          "name": "attributes",
          "description": "Structured attributes of the log record.",
          "schema": {
            "type": "object"
          }
        }
      ],
      "examples": [
        {
          "name": "hostLogExample",
          "description": "Logs that a manifest couldn't be parsed.",
          "params": [
            {
              "name": "level",
              "value": "warn"
            },
            {
              "name": "message",
              "value": "skipping a manifest that can't be parsed"
            },
            {
              "name": "attributes",
              "value": {
                "manifest": "Cargo.toml"
              }
            }
          ]
        }
      ]
    }
  ],
  "components": {
    "schemas": {
      "PullRequest": {
        "description": "A pull request.",
        "type": "object",
        "required": [
          "number",
          "url",
          "headBranch",
          "baseBranch",
          "version",
          "fingerprint"
        ],
        "properties": {
          "number": {
            "description": "The pull request's number.",
            "type": "integer"
          },
          "url": {
            "description": "Where a person can view the pull request, eg: \`https://github.com/acme/app/pull/12\`.",
            "type": "string"
          },
          "headBranch": {
            "description": "The branch the pull request is from, eg: \`doup/cargo/serde\`.",
            "type": "string"
          },
          "baseBranch": {
            "description": "The branch the pull request merges into, eg: \`main\`.",
            "type": "string"
          },
          "version": {
            "description": "The version the pull request updates to, a plain version, eg:\\n\`1.2.3\`, as it was last given in \`PullRequestContent.version\`. Opaque\\nto the host.\\n",
            "type": "string"
          },
          "fingerprint": {
            "description": "An opaque record of what built the pull request, eg: the host's\\nrevision & the plugins' digests & config, exactly as it was last\\ngiven in \`PullRequestContent.fingerprint\`. The host rebuilds the pull\\nrequest when it differs from its own. Empty when the pull request has\\nnone, eg: doup didn't make it.\\n",
            "type": "string"
          }
        }
      },
      "PullRequestContent": {
        "description": "The parts of a pull request that doup controls, to create or update one.",
        "type": "object",
        "required": [
          "baseBranch",
          "title",
          "body",
          "version",
          "fingerprint"
        ],
        "properties": {
          "baseBranch": {
            "description": "The branch the pull request merges into, eg: \`main\`.",
            "type": "string"
          },
          "title": {
            "type": "string"
          },
          "body": {
            "description": "The pull request's body, as markdown. The platform may truncate it to fit its own limits.",
            "type": "string"
          },
          "version": {
            "description": "The version the pull request updates to. The platform encodes it so\\nthat every method returns it as \`PullRequest.version\`.\\n",
            "type": "string"
          },
          "fingerprint": {
            "description": "See \`PullRequest.fingerprint\`. Opaque to the platform, which encodes\\nit so that every method returns it, unchanged, as\\n\`PullRequest.fingerprint\`. It is never empty & never holds\\nwhitespace.\\n",
            "type": "string",
            "pattern": "^\\\\S+$"
          }
        }
      },
      "RemoteBranches": {
        "description": "What \`inspectBranches\` found.",
        "type": "object",
        "required": [
          "defaultBranch",
          "defaultTip",
          "branches"
        ],
        "properties": {
          "defaultBranch": {
            "description": "The name of the repository's default branch, eg: \`main\`.",
            "type": "string"
          },
          "defaultTip": {
            "description": "The full hex ID of the commit at the default branch's tip, which every branch was compared to.",
            "type": "string"
          },
          "branches": {
            "description": "Every branch whose name starts with the prefix, in any order.",
            "type": "array",
            "items": {
              "$ref": "#/components/schemas/RemoteBranch"
            }
          }
        }
      },
      "RemoteBranch": {
        "description": "A branch found by \`inspectBranches\`.",
        "type": "object",
        "required": [
          "name",
          "tip",
          "comparison"
        ],
        "properties": {
          "name": {
            "description": "The branch's full name, eg: \`doup/cargo/serde\`, not \`refs/heads/...\`.",
            "type": "string"
          },
          "tip": {
            "description": "The full hex ID of the commit at the branch's tip.",
            "type": "string"
          },
          "comparison": {
            "description": "How the branch compares to the default branch, or null when the two\\ncan't be compared, eg: their histories are unrelated. doup never\\ntouches a branch it can't compare.\\n",
            "oneOf": [
              {
                "$ref": "#/components/schemas/BranchComparison"
              },
              {
                "type": "null"
              }
            ]
          }
        }
      },
      "BranchComparison": {
        "description": "How a branch compares to the default branch.",
        "type": "object",
        "required": [
          "authors",
          "behind"
        ],
        "properties": {
          "authors": {
            "description": "The author email of every commit on the branch that isn't on the\\ndefault branch, sorted & without duplicates. It must be complete:\\ndoup only rebuilds or deletes a branch whose commits doup authored,\\nso a missing author risks losing someone else's work. Empty when the\\nbranch has no commits of its own, eg: it was merged.\\n",
            "type": "array",
            "items": {
              "type": "string"
            }
          },
          "behind": {
            "description": "Whether the branch doesn't contain the default branch's tip, ie: it is behind it.",
            "type": "boolean"
          }
        }
      },
      "PluginErrorData": {
        "description": "The data of every error a plugin declares.",
        "type": "object",
        "required": [
          "causes"
        ],
        "properties": {
          "causes": {
            "description": "The messages of the error's causes, outermost first, eg: \`[\\"No such file or directory (os error 2)\\"]\`.",
            "type": "array",
            "items": {
              "type": "string"
            }
          }
        }
      }
    },
    "errors": {
      "InvalidConfig": {
        "code": -32020,
        "message": "The plugin's config is invalid.",
        "data": {
          "causes": []
        }
      },
      "InvalidInput": {
        "code": -32021,
        "message": "An argument is invalid.",
        "data": {
          "causes": []
        }
      },
      "InvalidWorkspace": {
        "code": -32022,
        "message": "The workspace holds something the plugin can't understand.",
        "data": {
          "causes": []
        }
      },
      "NotFound": {
        "code": -32023,
        "message": "Something the method needed doesn't exist.",
        "data": {
          "causes": []
        }
      },
      "Http": {
        "code": -32024,
        "message": "An HTTP request failed.",
        "data": {
          "causes": []
        }
      },
      "InvalidResponse": {
        "code": -32025,
        "message": "A remote service, or the host, answered with something the plugin can't understand.",
        "data": {
          "causes": []
        }
      },
      "Io": {
        "code": -32026,
        "message": "A file couldn't be read or written.",
        "data": {
          "causes": []
        }
      },
      "Container": {
        "code": -32027,
        "message": "Running a tool through host.run failed.",
        "data": {
          "causes": []
        }
      },
      "Unsupported": {
        "code": -32028,
        "message": "The plugin doesn't implement this optional method.",
        "data": {
          "causes": []
        }
      },
      "Other": {
        "code": -32029,
        "message": "Something else went wrong.",
        "data": {
          "causes": []
        }
      }
    },
    "tags": {
      "Plugin": {
        "name": "plugin",
        "description": "Methods the plugin implements & the host calls."
      },
      "Host": {
        "name": "host",
        "description": "Methods & notifications the host implements & the plugin calls."
      }
    }
  }
}`;
var exportMethods3 = {
  createPr: {
    name: "createPr",
    kind: "request",
    paramStructure: "by-name",
    params: [{ name: "headBranch", type: string, required: true }, { name: "content", type: ref(() => $PullRequestContent), required: true }],
    result: ref(() => $PullRequest)
  },
  updatePr: {
    name: "updatePr",
    kind: "request",
    paramStructure: "by-name",
    params: [{ name: "number", type: integer, required: true }, { name: "content", type: ref(() => $PullRequestContent), required: true }],
    result: ref(() => $PullRequest)
  },
  closePr: {
    name: "closePr",
    kind: "request",
    paramStructure: "by-name",
    params: [{ name: "number", type: integer, required: true }, { name: "comment", type: nullable(string), required: true }],
    result: ref(() => $PullRequest)
  },
  listOpenPrs: {
    name: "listOpenPrs",
    kind: "request",
    paramStructure: "by-name",
    params: [{ name: "headBranchPrefix", type: string, required: true }],
    result: list(ref(() => $PullRequest))
  },
  listClosedPrs: {
    name: "listClosedPrs",
    kind: "request",
    paramStructure: "by-name",
    params: [{ name: "headBranches", type: list(string), required: true }],
    result: list(ref(() => $PullRequest))
  },
  listNewPrs: {
    name: "listNewPrs",
    kind: "request",
    paramStructure: "by-name",
    params: [{ name: "headBranchPrefix", type: string, required: true }, { name: "since", type: string, required: true }],
    result: list(ref(() => $PullRequest))
  },
  inspectBranches: {
    name: "inspectBranches",
    kind: "request",
    paramStructure: "by-name",
    params: [{ name: "headBranchPrefix", type: string, required: true }],
    result: ref(() => $RemoteBranches)
  }
};
var importMethods3 = {
  hostVersion: {
    name: "host.version",
    kind: "request",
    paramStructure: "by-name",
    params: [],
    result: string
  },
  hostLog: {
    name: "host.log",
    kind: "notification",
    paramStructure: "by-name",
    params: [{ name: "level", type: ref(() => $HostLogLevel3), required: true }, { name: "message", type: string, required: true }, { name: "attributes", type: map(any), required: false }]
  }
};

class ExportsClient3 {
  #conn;
  constructor(conn) {
    this.#conn = conn;
  }
  async createPr(params, options) {
    return await this.#conn.call(exportMethods3.createPr, params, options);
  }
  async updatePr(params, options) {
    return await this.#conn.call(exportMethods3.updatePr, params, options);
  }
  async closePr(params, options) {
    return await this.#conn.call(exportMethods3.closePr, params, options);
  }
  async listOpenPrs(params, options) {
    return await this.#conn.call(exportMethods3.listOpenPrs, params, options);
  }
  async listClosedPrs(params, options) {
    return await this.#conn.call(exportMethods3.listClosedPrs, params, options);
  }
  async listNewPrs(params, options) {
    return await this.#conn.call(exportMethods3.listNewPrs, params, options);
  }
  async inspectBranches(params, options) {
    return await this.#conn.call(exportMethods3.inspectBranches, params, options);
  }
  async discover(options) {
    return await this.#conn.call(discoverMethod, undefined, options);
  }
}

class ImportsClient3 {
  #conn;
  constructor(conn) {
    this.#conn = conn;
  }
  async hostVersion(options) {
    return await this.#conn.call(importMethods3.hostVersion, undefined, options);
  }
  hostLog(params, options) {
    return this.#conn.notify(importMethods3.hostLog, params, options);
  }
}
function newComponent3(stream, makeExports, options = {}) {
  return serve(stream, (conn) => {
    const imports = new ImportsClient3(conn);
    const exports = makeExports(imports);
    requireHandlers(exports, ["createPr", "updatePr", "closePr", "listOpenPrs", "listClosedPrs", "listNewPrs", "inspectBranches"], "the exports");
    const context = options.context ?? ((call) => call);
    return {
      methods: {
        ["createPr"]: { desc: exportMethods3.createPr, handle: (params, call) => exports.createPr(params, context(call, imports)) },
        ["updatePr"]: { desc: exportMethods3.updatePr, handle: (params, call) => exports.updatePr(params, context(call, imports)) },
        ["closePr"]: { desc: exportMethods3.closePr, handle: (params, call) => exports.closePr(params, context(call, imports)) },
        ["listOpenPrs"]: { desc: exportMethods3.listOpenPrs, handle: (params, call) => exports.listOpenPrs(params, context(call, imports)) },
        ["listClosedPrs"]: { desc: exportMethods3.listClosedPrs, handle: (params, call) => exports.listClosedPrs(params, context(call, imports)) },
        ["listNewPrs"]: { desc: exportMethods3.listNewPrs, handle: (params, call) => exports.listNewPrs(params, context(call, imports)) },
        ["inspectBranches"]: { desc: exportMethods3.inspectBranches, handle: (params, call) => exports.inspectBranches(params, context(call, imports)) }
      },
      document: documentJSON3
    };
  }, options);
}
function newPeer3(stream, makeImports, options = {}) {
  return serve(stream, (conn) => {
    const exports = new ExportsClient3(conn);
    const imports = makeImports(exports);
    requireHandlers(imports, ["hostVersion", "hostLog"], "the imports");
    const context = options.context ?? ((call) => call);
    return {
      methods: {
        ["host.version"]: { desc: importMethods3.hostVersion, handle: (_params, call) => imports.hostVersion(context(call, exports)) },
        ["host.log"]: { desc: importMethods3.hostLog, handle: (params, call) => imports.hostLog(params, context(call, exports)) }
      }
    };
  }, options);
}

// projects/doup_plugin_ts/src/serve.ts
var optionalMethods = {
  ecosystem: ["resolveSources"],
  platform: ["inspectBranches"],
  notes: []
};
var hostLog;
function log(level, message, attributes) {
  if (hostLog)
    hostLog(level, message, attributes);
  else
    toStderr(`${level}: ${message}${attributes ? ` ${JSON.stringify(attributes)}` : ""}`);
}
var logger = {
  debug: (message, attributes) => log("debug", message, attributes),
  info: (message, attributes) => log("info", message, attributes),
  warn: (message, attributes) => log("warn", message, attributes),
  error: (message, attributes) => log("error", message, attributes)
};
function serve2(role, options) {
  const stdio = options.stream === undefined;
  const stream = options.stream ?? fromNode(process.stdin, process.stdout, (data, done) => {
    protocolWrite(data, (err) => done(err));
  });
  const plugin = role.plugin;
  const defaults = {};
  for (const name of role.optional) {
    defaults[name] = () => {
      throw unsupported(`the ${role.name} plugin doesn't implement ${name}`);
    };
  }
  const exports = new Proxy({}, {
    get(_facade, prop) {
      const value = Reflect.get(plugin, prop, plugin);
      if (typeof value === "function")
        return value.bind(plugin);
      if (typeof prop === "string" && Object.hasOwn(defaults, prop))
        return defaults[prop];
      return value;
    }
  });
  let conn;
  try {
    conn = role.newComponent(stream, (imports) => {
      hostLog = (level, message, attributes) => {
        const params = attributes === undefined ? { level, message } : { level, message, attributes };
        imports.hostLog(params).catch((err) => {
          toStderr(`${level}: ${message} (host.log failed: ${err?.message ?? String(err)})`);
        });
      };
      return exports;
    }, { context: (call, imports) => ({ ...call, host: imports }) });
  } catch (err) {
    if (!stdio)
      throw err;
    toStderr(`doup plugin: ${err.message}`);
    process.exit(1);
  }
  if (stdio) {
    setConsoleSink((level, message) => log(level, message));
    conn.closed.then((reason) => {
      setConsoleSink(undefined);
      if (reason)
        toStderr(`doup plugin: the connection ended: ${reason.message}`);
      process.exit(reason ? 1 : 0);
    });
  }
  return conn;
}
function serveEcosystem(plugin, options = {}) {
  return serve2({
    name: "ecosystem",
    optional: optionalMethods.ecosystem,
    newComponent,
    plugin
  }, options);
}
function servePlatform(plugin, options = {}) {
  return serve2({
    name: "platform",
    optional: optionalMethods.platform,
    newComponent: newComponent3,
    plugin
  }, options);
}
function serveNotes(plugin, options = {}) {
  return serve2({
    name: "notes",
    optional: optionalMethods.notes,
    newComponent: newComponent2,
    plugin
  }, options);
}

// projects/doup_plugin_ts/index.ts
guardStdout();
export {
  RpcError,
  containerError,
  exports_bindings as ecosystem,
  errorKinds,
  httpError,
  invalidConfig,
  invalidInput,
  invalidResponse,
  invalidWorkspace,
  ioError,
  logger,
  notFound,
  exports_bindings2 as notes,
  optionalMethods,
  otherError,
  exports_bindings3 as platform,
  pluginError,
  serveEcosystem,
  serveNotes,
  servePlatform,
  unsupported
};
