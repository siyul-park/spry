"""Stub of builtins: the types and functions every program sees. A function
whose body is ... is extern, implemented by the host; one with a body is
prelude, compiled with the program."""

from collections.abc import (
    Callable,
    Collection,
    ItemsView,
    Iterable,
    Iterator,
    KeysView,
    Mapping,
    MutableMapping,
    MutableSequence,
    Sequence,
    Set,
    Sized,
    ValuesView,
)
from typing import Any, Concatenate, NoReturn, Self, overload


class object:
    __class__: type
    __doc__: str | None

    def __init__(self) -> None: ...
    def __eq__(self, other: object, /) -> bool: ...
    def __ne__(self, other: object, /) -> bool: ...
    def __hash__(self) -> int: ...
    def __str__(self) -> str: ...
    def __repr__(self) -> str: ...
    def __setattr__(self, name: str, value: Any, /) -> None: ...
    def __delattr__(self, name: str, /) -> None: ...
    def __getattribute__(self, name: str, /) -> Any: ...


class type:
    __name__: str
    __qualname__: str
    __module__: str
    __mro__: tuple[type, ...]

    def __call__(self, *args: Any, **kwargs: Any) -> Any: ...
    def mro(self) -> list[type]: ...


class super:
    def __init__(self, *args: Any) -> None: ...


class staticmethod[**P, R]:
    def __init__(self, f: Callable[P, R], /) -> None: ...
    @overload
    def __get__(self, instance: None, owner: type, /) -> Callable[P, R]: ...
    @overload
    def __get__(
        self, instance: object, owner: type | None = None, /
    ) -> Callable[P, R]: ...
    def __call__(self, *args: P.args, **kwargs: P.kwargs) -> R: ...


class classmethod[T, **P, R]:
    def __init__(self, f: Callable[Concatenate[type[T], P], R], /) -> None: ...
    @overload
    def __get__(
        self, instance: T, owner: type[T] | None = None, /
    ) -> Callable[P, R]: ...
    @overload
    def __get__(self, instance: None, owner: type[T], /) -> Callable[P, R]: ...


class property:
    fget: Callable[[Any], Any] | None
    fset: Callable[[Any, Any], None] | None
    fdel: Callable[[Any], None] | None

    def __init__(
        self,
        fget: Callable[[Any], Any] | None = None,
        fset: Callable[[Any, Any], None] | None = None,
        fdel: Callable[[Any], None] | None = None,
        doc: str | None = None,
    ) -> None: ...
    def getter(self, fget: Callable[[Any], Any], /) -> property: ...
    def setter(self, fset: Callable[[Any, Any], None], /) -> property: ...
    def deleter(self, fdel: Callable[[Any], None], /) -> property: ...
    @overload
    def __get__(self, instance: None, owner: type, /) -> Self: ...
    @overload
    def __get__(self, instance: object, owner: type | None = None, /) -> Any: ...
    def __set__(self, instance: Any, value: Any, /) -> None: ...
    def __delete__(self, instance: Any, /) -> None: ...


class function:
    __name__: str
    __qualname__: str
    __module__: str


class NoneType:
    def __bool__(self) -> bool: ...


class NotImplementedType: ...


class EllipsisType: ...


NotImplemented: NotImplementedType
Ellipsis: EllipsisType


class int:
    @overload
    def __new__(cls, x: str | bytes | float = ..., /) -> Self: ...
    @overload
    def __new__(cls, x: str | bytes, /, base: int) -> Self: ...
    def bit_length(self) -> int: ...
    @overload
    def __add__(self, other: int, /) -> int: ...
    @overload
    def __add__(self, other: float, /) -> float: ...
    @overload
    def __sub__(self, other: int, /) -> int: ...
    @overload
    def __sub__(self, other: float, /) -> float: ...
    @overload
    def __mul__(self, other: int, /) -> int: ...
    @overload
    def __mul__(self, other: float, /) -> float: ...
    def __truediv__(self, other: float, /) -> float: ...
    @overload
    def __floordiv__(self, other: int, /) -> int: ...
    @overload
    def __floordiv__(self, other: float, /) -> float: ...
    @overload
    def __mod__(self, other: int, /) -> int: ...
    @overload
    def __mod__(self, other: float, /) -> float: ...
    @overload
    def __divmod__(self, other: int, /) -> tuple[int, int]: ...
    @overload
    def __divmod__(self, other: float, /) -> tuple[float, float]: ...
    @overload
    def __pow__(self, other: int, /) -> int | float: ...
    @overload
    def __pow__(self, other: float, /) -> float: ...
    @overload
    def __radd__(self, other: int, /) -> int: ...
    @overload
    def __radd__(self, other: float, /) -> float: ...
    @overload
    def __rsub__(self, other: int, /) -> int: ...
    @overload
    def __rsub__(self, other: float, /) -> float: ...
    @overload
    def __rmul__(self, other: int, /) -> int: ...
    @overload
    def __rmul__(self, other: float, /) -> float: ...
    def __rtruediv__(self, other: float, /) -> float: ...
    @overload
    def __rfloordiv__(self, other: int, /) -> int: ...
    @overload
    def __rfloordiv__(self, other: float, /) -> float: ...
    @overload
    def __rmod__(self, other: int, /) -> int: ...
    @overload
    def __rmod__(self, other: float, /) -> float: ...
    def __rpow__(self, other: float, /) -> float: ...
    def __and__(self, other: int, /) -> int: ...
    def __or__(self, other: int, /) -> int: ...
    def __xor__(self, other: int, /) -> int: ...
    def __lshift__(self, other: int, /) -> int: ...
    def __rshift__(self, other: int, /) -> int: ...
    def __rand__(self, other: int, /) -> int: ...
    def __ror__(self, other: int, /) -> int: ...
    def __rxor__(self, other: int, /) -> int: ...
    def __rlshift__(self, other: int, /) -> int: ...
    def __rrshift__(self, other: int, /) -> int: ...
    def __neg__(self) -> int: ...
    def __pos__(self) -> int: ...
    def __invert__(self) -> int: ...
    def __abs__(self) -> int: ...
    def __lt__(self, other: float, /) -> bool: ...
    def __le__(self, other: float, /) -> bool: ...
    def __gt__(self, other: float, /) -> bool: ...
    def __ge__(self, other: float, /) -> bool: ...
    def __eq__(self, other: object, /) -> bool: ...
    def __hash__(self) -> int: ...
    def __bool__(self) -> bool: ...
    def __int__(self) -> int: ...
    def __float__(self) -> float: ...
    def __index__(self) -> int: ...


class bool(int):
    def __new__(cls, o: object = ..., /) -> Self: ...
    @overload
    def __and__(self, other: bool, /) -> bool: ...
    @overload
    def __and__(self, other: int, /) -> int: ...
    @overload
    def __or__(self, other: bool, /) -> bool: ...
    @overload
    def __or__(self, other: int, /) -> int: ...
    @overload
    def __xor__(self, other: bool, /) -> bool: ...
    @overload
    def __xor__(self, other: int, /) -> int: ...
    def __invert__(self) -> int: ...


class float:
    def __new__(cls, x: str | bytes | float = ..., /) -> Self: ...
    def is_integer(self) -> bool: ...
    def __add__(self, other: float, /) -> float: ...
    def __sub__(self, other: float, /) -> float: ...
    def __mul__(self, other: float, /) -> float: ...
    def __truediv__(self, other: float, /) -> float: ...
    def __floordiv__(self, other: float, /) -> float: ...
    def __mod__(self, other: float, /) -> float: ...
    def __divmod__(self, other: float, /) -> tuple[float, float]: ...
    def __pow__(self, other: float, /) -> float: ...
    def __radd__(self, other: float, /) -> float: ...
    def __rsub__(self, other: float, /) -> float: ...
    def __rmul__(self, other: float, /) -> float: ...
    def __rtruediv__(self, other: float, /) -> float: ...
    def __rfloordiv__(self, other: float, /) -> float: ...
    def __rmod__(self, other: float, /) -> float: ...
    def __rpow__(self, other: float, /) -> float: ...
    def __neg__(self) -> float: ...
    def __pos__(self) -> float: ...
    def __abs__(self) -> float: ...
    def __lt__(self, other: float, /) -> bool: ...
    def __le__(self, other: float, /) -> bool: ...
    def __gt__(self, other: float, /) -> bool: ...
    def __ge__(self, other: float, /) -> bool: ...
    def __eq__(self, other: object, /) -> bool: ...
    def __hash__(self) -> int: ...
    def __bool__(self) -> bool: ...
    def __int__(self) -> int: ...
    def __float__(self) -> float: ...


class complex:
    real: float
    imag: float

    def __new__(cls, real: complex | float = ..., imag: float = ..., /) -> Self: ...
    def __add__(self, other: complex, /) -> complex: ...
    def __sub__(self, other: complex, /) -> complex: ...
    def __mul__(self, other: complex, /) -> complex: ...
    def __truediv__(self, other: complex, /) -> complex: ...
    def __neg__(self) -> complex: ...
    def __eq__(self, other: object, /) -> bool: ...
    def __hash__(self) -> int: ...
    def conjugate(self) -> complex: ...


class str:
    def __new__(cls, object: object = ..., /) -> Self: ...
    def upper(self) -> str: ...
    def lower(self) -> str: ...
    def split(self, sep: str | None = None, maxsplit: int = -1) -> list[str]: ...
    def join(self, iterable: Iterable[str], /) -> str: ...
    def replace(self, old: str, new: str, count: int = -1, /) -> str: ...
    def strip(self, chars: str | None = None, /) -> str: ...
    def lstrip(self, chars: str | None = None, /) -> str: ...
    def rstrip(self, chars: str | None = None, /) -> str: ...
    def center(self, width: int, fillchar: str = " ", /) -> str: ...
    def ljust(self, width: int, fillchar: str = " ", /) -> str: ...
    def rjust(self, width: int, fillchar: str = " ", /) -> str: ...
    def zfill(self, width: int, /) -> str: ...
    def startswith(
        self,
        prefix: str | tuple[str, ...],
        start: int | None = None,
        end: int | None = None,
        /,
    ) -> bool: ...
    def endswith(
        self,
        suffix: str | tuple[str, ...],
        start: int | None = None,
        end: int | None = None,
        /,
    ) -> bool: ...
    def find(
        self, sub: str, start: int | None = None, end: int | None = None, /
    ) -> int: ...
    def index(
        self, sub: str, start: int | None = None, end: int | None = None, /
    ) -> int: ...
    def count(
        self, sub: str, start: int | None = None, end: int | None = None, /
    ) -> int: ...
    def isdigit(self) -> bool: ...
    def isalpha(self) -> bool: ...
    def isspace(self) -> bool: ...
    def encode(self, encoding: str = "utf-8", errors: str = "strict") -> bytes: ...
    def splitlines(self, keepends: bool = False) -> list[str]: ...
    def title(self) -> str: ...
    def capitalize(self) -> str: ...
    def format(self, *args: object, **kwargs: object) -> str: ...
    def __add__(self, other: str, /) -> str: ...
    def __mul__(self, other: int, /) -> str: ...
    def __rmul__(self, other: int, /) -> str: ...
    def __mod__(self, other: object, /) -> str: ...
    def __contains__(self, key: str, /) -> bool: ...
    @overload
    def __getitem__(self, key: int, /) -> str: ...
    @overload
    def __getitem__(self, key: slice, /) -> str: ...
    def __len__(self) -> int: ...
    def __iter__(self) -> Iterator[str]: ...
    def __lt__(self, other: str, /) -> bool: ...
    def __le__(self, other: str, /) -> bool: ...
    def __gt__(self, other: str, /) -> bool: ...
    def __ge__(self, other: str, /) -> bool: ...
    def __eq__(self, other: object, /) -> bool: ...
    def __hash__(self) -> int: ...
    def __bool__(self) -> bool: ...


class bytes:
    @overload
    def __new__(cls, source: Iterable[int] | int = ..., /) -> Self: ...
    @overload
    def __new__(cls, source: str, /, encoding: str, errors: str = "strict") -> Self: ...
    def decode(self, encoding: str = "utf-8", errors: str = "strict") -> str: ...
    def hex(self) -> str: ...
    def __add__(self, other: bytes, /) -> bytes: ...
    def __mul__(self, other: int, /) -> bytes: ...
    def __rmul__(self, other: int, /) -> bytes: ...
    def __contains__(self, key: int | bytes, /) -> bool: ...
    @overload
    def __getitem__(self, key: int, /) -> int: ...
    @overload
    def __getitem__(self, key: slice, /) -> bytes: ...
    def __len__(self) -> int: ...
    def __iter__(self) -> Iterator[int]: ...
    def __lt__(self, other: bytes, /) -> bool: ...
    def __le__(self, other: bytes, /) -> bool: ...
    def __gt__(self, other: bytes, /) -> bool: ...
    def __ge__(self, other: bytes, /) -> bool: ...
    def __eq__(self, other: object, /) -> bool: ...
    def __hash__(self) -> int: ...
    def __bool__(self) -> bool: ...


class slice:
    start: Any
    stop: Any
    step: Any

    def __init__(self, *args: Any) -> None: ...


class tuple[T](Sequence[T]):
    def __new__(cls, iterable: Iterable[T] = ..., /) -> Self: ...
    def count(self, value: object, /) -> int: ...
    def index(self, value: object, start: int = 0, stop: int = ..., /) -> int: ...
    @overload
    def __getitem__(self, key: int, /) -> T: ...
    @overload
    def __getitem__(self, key: slice, /) -> tuple[T, ...]: ...
    def __len__(self) -> int: ...
    def __iter__(self) -> Iterator[T]: ...
    def __contains__(self, key: object, /) -> bool: ...
    def __add__[U](self, other: tuple[U, ...], /) -> tuple[T | U, ...]: ...
    def __mul__(self, other: int, /) -> tuple[T, ...]: ...
    def __rmul__(self, other: int, /) -> tuple[T, ...]: ...
    def __lt__(self, other: tuple[object, ...], /) -> bool: ...
    def __le__(self, other: tuple[object, ...], /) -> bool: ...
    def __gt__(self, other: tuple[object, ...], /) -> bool: ...
    def __ge__(self, other: tuple[object, ...], /) -> bool: ...
    def __eq__(self, other: object, /) -> bool: ...
    def __hash__(self) -> int: ...


class list[T](MutableSequence[T]):
    @overload
    def __init__(self) -> None: ...
    @overload
    def __init__(self, iterable: Iterable[T], /) -> None: ...
    def append(self, object: T, /) -> None: ...
    def extend(self, iterable: Iterable[T], /) -> None: ...
    def pop(self, index: int = -1, /) -> T: ...
    def insert(self, index: int, object: T, /) -> None: ...
    def remove(self, value: T, /) -> None: ...
    def index(self, value: T, start: int = 0, stop: int = ..., /) -> int: ...
    def count(self, value: T, /) -> int: ...
    def sort(
        self, *, key: Callable[[T], Any] | None = None, reverse: bool = False
    ) -> None: ...
    def reverse(self) -> None: ...
    def copy(self) -> list[T]: ...
    def clear(self) -> None: ...
    @overload
    def __getitem__(self, key: int, /) -> T: ...
    @overload
    def __getitem__(self, key: slice, /) -> list[T]: ...
    @overload
    def __setitem__(self, key: int, value: T, /) -> None: ...
    @overload
    def __setitem__(self, key: slice, value: Iterable[T], /) -> None: ...
    def __delitem__(self, key: int | slice, /) -> None: ...
    def __len__(self) -> int: ...
    def __iter__(self) -> Iterator[T]: ...
    def __contains__(self, key: object, /) -> bool: ...
    def __add__(self, other: list[T], /) -> list[T]: ...
    def __mul__(self, other: int, /) -> list[T]: ...
    def __rmul__(self, other: int, /) -> list[T]: ...
    def __iadd__(self, other: Iterable[T], /) -> Self: ...
    def __imul__(self, other: int, /) -> Self: ...
    def __eq__(self, other: object, /) -> bool: ...
    def __lt__(self, other: list[T], /) -> bool: ...
    def __le__(self, other: list[T], /) -> bool: ...
    def __gt__(self, other: list[T], /) -> bool: ...
    def __ge__(self, other: list[T], /) -> bool: ...
    def __reversed__(self) -> Iterator[T]: ...


class dict[K, V](MutableMapping[K, V]):
    @overload
    def __init__(self) -> None: ...
    @overload
    def __init__(self, mapping: Mapping[K, V], /) -> None: ...
    @overload
    def __init__(self, iterable: Iterable[tuple[K, V]], /) -> None: ...
    @overload
    def get(self, key: K, /) -> V | None: ...
    @overload
    def get[D](self, key: K, default: V | D, /) -> V | D: ...
    def items(self) -> ItemsView[K, V]: ...
    def keys(self) -> KeysView[K]: ...
    def values(self) -> ValuesView[V]: ...
    @overload
    def pop(self, key: K, /) -> V: ...
    @overload
    def pop[D](self, key: K, default: V | D, /) -> V | D: ...
    def setdefault(self, key: K, default: V, /) -> V: ...
    def update(self, other: Mapping[K, V], /) -> None: ...
    def copy(self) -> dict[K, V]: ...
    def clear(self) -> None: ...
    def __getitem__(self, key: K, /) -> V: ...
    def __setitem__(self, key: K, value: V, /) -> None: ...
    def __delitem__(self, key: K, /) -> None: ...
    def __len__(self) -> int: ...
    def __iter__(self) -> Iterator[K]: ...
    def __contains__(self, key: object, /) -> bool: ...
    def __eq__(self, other: object, /) -> bool: ...


class set[T](Collection[T]):
    @overload
    def __init__(self) -> None: ...
    @overload
    def __init__(self, iterable: Iterable[T], /) -> None: ...
    def add(self, element: T, /) -> None: ...
    def discard(self, element: T, /) -> None: ...
    def remove(self, element: T, /) -> None: ...
    def pop(self) -> T: ...
    def union[U](self, *others: Iterable[U]) -> set[T | U]: ...
    def intersection(self, *others: Iterable[object]) -> set[T]: ...
    def difference(self, *others: Iterable[object]) -> set[T]: ...
    def update(self, *others: Iterable[T]) -> None: ...
    def copy(self) -> set[T]: ...
    def clear(self) -> None: ...
    def __len__(self) -> int: ...
    def __iter__(self) -> Iterator[T]: ...
    def __contains__(self, key: object, /) -> bool: ...
    def __and__(self, other: Set[object], /) -> set[T]: ...
    def __or__[U](self, other: Set[U], /) -> set[T | U]: ...
    def __sub__(self, other: Set[object], /) -> set[T]: ...
    def __xor__[U](self, other: Set[U], /) -> set[T | U]: ...
    def __eq__(self, other: object, /) -> bool: ...


class frozenset[T](Collection[T]):
    @overload
    def __new__(cls) -> Self: ...
    @overload
    def __new__(cls, iterable: Iterable[T], /) -> Self: ...
    def __len__(self) -> int: ...
    def __iter__(self) -> Iterator[T]: ...
    def __contains__(self, key: object, /) -> bool: ...
    def __eq__(self, other: object, /) -> bool: ...
    def __hash__(self) -> int: ...


class range(Sequence[int]):
    start: int
    stop: int
    step: int

    @overload
    def __new__(cls, stop: int, /) -> Self: ...
    @overload
    def __new__(cls, start: int, stop: int, step: int = 1, /) -> Self: ...
    def __len__(self) -> int: ...
    def __iter__(self) -> Iterator[int]: ...
    def __contains__(self, key: object, /) -> bool: ...
    @overload
    def __getitem__(self, key: int, /) -> int: ...
    @overload
    def __getitem__(self, key: slice, /) -> range: ...
    def __reversed__(self) -> Iterator[int]: ...


class enumerate[T](Iterator[tuple[int, T]]):
    _it: Iterator[T]
    _i: int

    def __init__(self, iterable: Iterable[T], start: int = 0) -> None:
        self._it = iter(iterable)
        self._i = start

    def __iter__(self) -> Self:
        return self

    def __next__(self) -> tuple[int, T]:
        value = next(self._it)
        i = self._i
        self._i = i + 1
        return (i, value)


class zip[T](Iterator[T]):
    @overload
    def __new__[A](cls, a: Iterable[A], /) -> zip[tuple[A]]: ...
    @overload
    def __new__[A, B](cls, a: Iterable[A], b: Iterable[B], /) -> zip[tuple[A, B]]: ...
    @overload
    def __new__[A, B, C](
        cls, a: Iterable[A], b: Iterable[B], c: Iterable[C], /
    ) -> zip[tuple[A, B, C]]: ...
    def __iter__(self) -> Self: ...
    def __next__(self) -> T: ...


class map[T](Iterator[T]):
    _f: Callable[..., T]
    _its: list[Iterator[Any]]

    @overload
    def __init__[A](self, function: Callable[[A], T], a: Iterable[A], /) -> None: ...
    @overload
    def __init__[A, B](
        self, function: Callable[[A, B], T], a: Iterable[A], b: Iterable[B], /
    ) -> None: ...
    def __init__(self, function, *iterables):
        self._f = function
        self._its = [iter(it) for it in iterables]

    def __iter__(self) -> Self:
        return self

    def __next__(self) -> T:
        args = [next(it) for it in self._its]
        return self._f(*args)


class filter[T](Iterator[T]):
    _f: Callable[[T], object] | None
    _it: Iterator[T]

    @overload
    def __init__(self, function: None, iterable: Iterable[T], /) -> None: ...
    @overload
    def __init__(
        self, function: Callable[[T], object], iterable: Iterable[T], /
    ) -> None: ...
    def __init__(self, function, iterable):
        self._f = function
        self._it = iter(iterable)

    def __iter__(self) -> Self:
        return self

    def __next__(self) -> T:
        while True:
            value = next(self._it)
            if self._f is None:
                if value:
                    return value
            elif self._f(value):
                return value


class reversed[T](Iterator[T]):
    _seq: Sequence[T]
    _i: int

    def __init__(self, sequence: Sequence[T], /) -> None:
        self._seq = sequence
        self._i = len(sequence)

    def __iter__(self) -> Self:
        return self

    def __next__(self) -> T:
        if self._i <= 0:
            raise StopIteration
        self._i = self._i - 1
        return self._seq[self._i]


class BaseException:
    args: tuple[object, ...]
    __cause__: BaseException | None
    __context__: BaseException | None
    __suppress_context__: bool
    __traceback__: object | None

    def __init__(self, *args: object) -> None: ...
    def with_traceback(self, tb: object, /) -> Self: ...


class GeneratorExit(BaseException): ...


class KeyboardInterrupt(BaseException): ...


class SystemExit(BaseException):
    code: object


class Exception(BaseException): ...


class StopIteration(Exception):
    value: object


class ArithmeticError(Exception): ...


class ZeroDivisionError(ArithmeticError): ...


class OverflowError(ArithmeticError): ...


class AssertionError(Exception): ...


class AttributeError(Exception): ...


class ImportError(Exception):
    name: str | None
    path: str | None


class ModuleNotFoundError(ImportError): ...


class LookupError(Exception): ...


class IndexError(LookupError): ...


class KeyError(LookupError): ...


class NameError(Exception): ...


class UnboundLocalError(NameError): ...


class OSError(Exception):
    errno: int | None
    strerror: str | None


class RuntimeError(Exception): ...


class NotImplementedError(RuntimeError): ...


class RecursionError(RuntimeError): ...


class SyntaxError(Exception):
    msg: str
    lineno: int | None
    offset: int | None


class TypeError(Exception): ...


class ValueError(Exception): ...


class UnicodeError(ValueError): ...


def print(
    *values: object,
    sep: str | None = " ",
    end: str | None = "\n",
    file: object = None,
    flush: bool = False,
) -> None: ...
def len(obj: Sized, /) -> int: ...
def repr(obj: object, /) -> str: ...
def ascii(obj: object, /) -> str: ...
def ord(c: str | bytes, /) -> int: ...
def chr(i: int, /) -> str: ...
def hex(number: int, /) -> str: ...
def bin(number: int, /) -> str: ...
def hash(obj: object, /) -> int: ...
def id(obj: object, /) -> int: ...
def isinstance(obj: object, class_or_tuple: type | tuple[type, ...], /) -> bool: ...
def issubclass(cls: type, class_or_tuple: type | tuple[type, ...], /) -> bool: ...
def hasattr(obj: object, name: str, /) -> bool: ...
def setattr(obj: object, name: str, value: object, /) -> None: ...


@overload
def getattr(obj: object, name: str, /) -> Any: ...
@overload
def getattr[D](obj: object, name: str, default: D, /) -> Any | D: ...


@overload
def abs(x: int, /) -> int: ...
@overload
def abs(x: float, /) -> float: ...


@overload
def divmod(x: int, y: int, /) -> tuple[int, int]: ...
@overload
def divmod(x: float, y: float, /) -> tuple[float, float]: ...


@overload
def round(number: float, ndigits: None = None) -> int: ...
@overload
def round(number: float, ndigits: int) -> float: ...


@overload
def iter[T](obj: Iterable[T], /) -> Iterator[T]: ...
@overload
def iter[T](function: Callable[[], T | None], sentinel: None, /) -> Iterator[T]: ...


@overload
def next[T](i: Iterator[T], /) -> T: ...
@overload
def next[T, D](i: Iterator[T], default: D, /) -> T | D: ...


def any(iterable: Iterable[object], /) -> bool:
    for element in iterable:
        if element:
            return True
    return False


def all(iterable: Iterable[object], /) -> bool:
    for element in iterable:
        if not element:
            return False
    return True


@overload
def sum(iterable: Iterable[int], /) -> int: ...
@overload
def sum(iterable: Iterable[float], /) -> float: ...
@overload
def sum[T](iterable: Iterable[T], /, start: T) -> T: ...
def sum(iterable, /, start=0):
    total = start
    for element in iterable:
        total = total + element
    return total


def sorted[T](
    iterable: Iterable[T],
    /,
    *,
    key: Callable[[T], Any] | None = None,
    reverse: bool = False,
) -> list[T]:
    result = list(iterable)
    result.sort(key=key, reverse=reverse)
    return result


@overload
def min[T](iterable: Iterable[T], /, *, key: Callable[[T], Any] | None = None) -> T: ...
@overload
def min[T](a: T, b: T, /, *rest: T, key: Callable[[T], Any] | None = None) -> T: ...
@overload
def min[T, D](
    iterable: Iterable[T], /, *, key: Callable[[T], Any] | None = None, default: D
) -> T | D: ...
def min(first, /, *rest, key=None, **kwargs):
    if rest:
        items = [first, *rest]
    else:
        items = list(first)
    if not items:
        if "default" in kwargs:
            return kwargs["default"]
        raise ValueError("min() iterable argument is empty")
    best = items[0]
    for item in items[1:]:
        if key is None:
            if item < best:
                best = item
        elif key(item) < key(best):
            best = item
    return best


@overload
def max[T](iterable: Iterable[T], /, *, key: Callable[[T], Any] | None = None) -> T: ...
@overload
def max[T](a: T, b: T, /, *rest: T, key: Callable[[T], Any] | None = None) -> T: ...
@overload
def max[T, D](
    iterable: Iterable[T], /, *, key: Callable[[T], Any] | None = None, default: D
) -> T | D: ...
def max(first, /, *rest, key=None, **kwargs):
    if rest:
        items = [first, *rest]
    else:
        items = list(first)
    if not items:
        if "default" in kwargs:
            return kwargs["default"]
        raise ValueError("max() iterable argument is empty")
    best = items[0]
    for item in items[1:]:
        if key is None:
            if item > best:
                best = item
        elif key(item) > key(best):
            best = item
    return best


# Prelude: the builtins that loop over their operands or call back into
# Python. A host function can neither resume a generator nor re-enter the VM,
# so a call of one of these builtins resolves to the function below, compiled
# with the program and specialized for the operand types of the call site
# (types/prelude.go picks the variant). An iterable is walked once, so a
# generator is consumed as CPython does.
def __any__(iterable):
    for element in iterable:
        if element:
            return True
    return False


def __all__(iterable):
    for element in iterable:
        if not element:
            return False
    return True


def __sum__(iterable, start=0):
    total = start
    for element in iterable:
        total = total + element
    return total


# CPython sums floats with Neumaier compensation (bltinmodule.c, 3.12).
def __sumf__(iterable, start=0.0):
    total = float(start)
    c = 0.0
    for element in iterable:
        x = float(element)
        t = total + x
        if abs(total) >= abs(x):
            c = c + ((total - t) + x)
        else:
            c = c + ((x - t) + total)
        total = t
    if c != 0.0 and c - c == 0.0:
        total = total + c
    return total


def __min__(iterable):
    first = True
    for item in iterable:
        if first:
            best = item
            first = False
        elif item < best:
            best = item
    if first:
        raise ValueError("min() iterable argument is empty")
    return best


def __mind__(iterable, default):
    first = True
    for item in iterable:
        if first:
            best = item
            first = False
        elif item < best:
            best = item
    if first:
        return default
    return best


# The best item and its key are one-item lists, so that the loop has no name
# that may be unbound while it calls key (minivm's optimizer fails on that), and
# key runs once per item.
def __minkey__(iterable, key):
    best = []
    kbest = []
    for item in iterable:
        k = key(item)
        if not best:
            best.append(item)
            kbest.append(k)
        elif k < kbest[0]:
            best[0] = item
            kbest[0] = k
    if not best:
        raise ValueError("min() iterable argument is empty")
    return best[0]


def __minkd__(iterable, key, default):
    best = []
    kbest = []
    for item in iterable:
        k = key(item)
        if not best:
            best.append(item)
            kbest.append(k)
        elif k < kbest[0]:
            best[0] = item
            kbest[0] = k
    if not best:
        return default
    return best[0]


def __min2__(a, b):
    if b < a:
        return b
    return a


def __min2key__(a, b, key):
    ka = key(a)
    kb = key(b)
    if kb < ka:
        return b
    return a


def __minn__(a, b, *rest):
    best = a
    if b < best:
        best = b
    for item in rest:
        if item < best:
            best = item
    return best


def __minnkey__(a, b, *rest, key):
    best = a
    kbest = key(a)
    kb = key(b)
    if kb < kbest:
        best = b
        kbest = kb
    for item in rest:
        k = key(item)
        if k < kbest:
            best = item
            kbest = k
    return best


def __max__(iterable):
    first = True
    for item in iterable:
        if first:
            best = item
            first = False
        elif item > best:
            best = item
    if first:
        raise ValueError("max() iterable argument is empty")
    return best


def __maxd__(iterable, default):
    first = True
    for item in iterable:
        if first:
            best = item
            first = False
        elif item > best:
            best = item
    if first:
        return default
    return best


# The best item and its key are one-item lists, so that the loop has no name
# that may be unbound while it calls key (minivm's optimizer fails on that), and
# key runs once per item.
def __maxkey__(iterable, key):
    best = []
    kbest = []
    for item in iterable:
        k = key(item)
        if not best:
            best.append(item)
            kbest.append(k)
        elif k > kbest[0]:
            best[0] = item
            kbest[0] = k
    if not best:
        raise ValueError("max() iterable argument is empty")
    return best[0]


def __maxkd__(iterable, key, default):
    best = []
    kbest = []
    for item in iterable:
        k = key(item)
        if not best:
            best.append(item)
            kbest.append(k)
        elif k > kbest[0]:
            best[0] = item
            kbest[0] = k
    if not best:
        return default
    return best[0]


def __max2__(a, b):
    if b > a:
        return b
    return a


def __max2key__(a, b, key):
    ka = key(a)
    kb = key(b)
    if kb > ka:
        return b
    return a


def __maxn__(a, b, *rest):
    best = a
    if b > best:
        best = b
    for item in rest:
        if item > best:
            best = item
    return best


def __maxnkey__(a, b, *rest, key):
    best = a
    kbest = key(a)
    kb = key(b)
    if kb > kbest:
        best = b
        kbest = kb
    for item in rest:
        k = key(item)
        if k > kbest:
            best = item
            kbest = k
    return best


def __sumstr__(iterable, start):
    raise TypeError("sum() can't sum strings [use ''.join(seq) instead]")


def __sortfloats__(items: list[float], reverse: bool, /) -> list[float]: ...
def __sortints__(items: list[int], reverse: bool, /) -> list[int]: ...
def __sortstrs__(items: list[str], reverse: bool, /) -> list[str]: ...


# A list of floats, ints or strs without key= is sorted by the host: the
# comparison of these types is the host's, so no compiled code is needed.
def __sortedfloats__(iterable, reverse=False):
    items = []
    for x in iterable:
        items.append(x)
    return __sortfloats__(items, reverse)


def __sortedints__(iterable, reverse=False):
    items = []
    for x in iterable:
        items.append(x)
    return __sortints__(items, reverse)


def __sortedstrs__(iterable, reverse=False):
    items = []
    for x in iterable:
        items.append(x)
    return __sortstrs__(items, reverse)


def __sorted__(iterable, reverse=False):
    src = []
    for x in iterable:
        src.append(x)
    n = len(src)
    dst = []
    for x in src:
        dst.append(x)
    width = 1
    while width < n:
        start = 0
        k = 0
        while start < n:
            mid = start + width
            if mid > n:
                mid = n
            end = start + 2 * width
            if end > n:
                end = n
            i = start
            j = mid
            while i < mid and j < end:
                if reverse:
                    right = src[i] < src[j]
                else:
                    right = src[j] < src[i]
                if right:
                    dst[k] = src[j]
                    j += 1
                else:
                    dst[k] = src[i]
                    i += 1
                k += 1
            while i < mid:
                dst[k] = src[i]
                i += 1
                k += 1
            while j < end:
                dst[k] = src[j]
                j += 1
                k += 1
            start += 2 * width
        tmp = src
        src = dst
        dst = tmp
        width *= 2
    return src


def __sortedkey__(iterable, key, reverse=False):
    items = []
    keys = []
    for x in iterable:
        items.append(x)
        keys.append(key(x))
    n = len(items)
    order = []
    for i in range(n):
        order.append(i)
    width = 1
    while width < n:
        merged = []
        start = 0
        while start < n:
            mid = start + width
            if mid > n:
                mid = n
            end = start + 2 * width
            if end > n:
                end = n
            i = start
            j = mid
            while i < mid and j < end:
                if reverse:
                    right = keys[order[i]] < keys[order[j]]
                else:
                    right = keys[order[j]] < keys[order[i]]
                if right:
                    merged.append(order[j])
                    j += 1
                else:
                    merged.append(order[i])
                    i += 1
            while i < mid:
                merged.append(order[i])
                i += 1
            while j < end:
                merged.append(order[j])
                j += 1
            start += 2 * width
        order = merged
        width *= 2
    out = []
    for i in order:
        out.append(items[i])
    return out
