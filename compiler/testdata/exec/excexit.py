def main() -> None:
    try:
        raise SystemExit(3)
    finally:
        print("cleanup before exit")


main()
print("unreachable")
