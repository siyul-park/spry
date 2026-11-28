; O0
func __main__.<module>
@b0:
; globals.py:0
0000:	global.get 0x0000
0003:	local.set 0x00
0005:	local.get 0x00
0007:	i32.eqz
0008:	br_if L0014
@b1:
0011:	br L0083
@b2:
L0014:
0014:	i32.const 0x00000000
0019:	i32.eqz
0020:	global.set 0x0000
0023:	const.get 0x0000
0026:	global.set 0x0001
0029:	const.get 0x0001
0032:	global.set 0x0002
; globals.py:1
0035:	i64.const 0x0000000000000000
0044:	global.set 0x0003
; globals.py:10
0047:	i64.const 0x0000000000000002
0056:	const.get 0x0002
0059:	call
0060:	drop
; globals.py:11
0061:	global.get 0x0003
0064:	local.set 0x01
0066:	local.get 0x01
0068:	const.get 0x0003
0071:	call
0072:	const.get 0x0004
0075:	string.concat
0076:	const.get 0x0005
0079:	call
0080:	br L0083
L0083:
0083:	nop

func __main__.bump
.local 0 by
@b0:
; globals.py:6
0000:	global.get 0x0003
0003:	local.set 0x01
0005:	local.get 0x01
0007:	ref.test 0x0000
0010:	local.get 0x00
0012:	ref.test 0x0000
0015:	i32.and
0016:	i32.eqz
0017:	br_if L0050
0020:	local.get 0x01
0022:	ref.cast 0x0000
0025:	local.get 0x00
0027:	ref.cast 0x0000
0030:	i64.add_ovf_s
0031:	br_if L0049
L0034:
0034:	local.set 0x01
0036:	local.get 0x01
0038:	global.set 0x0003
; globals.py:7
0041:	global.get 0x0003
0044:	local.set 0x01
0046:	local.get 0x01
0048:	return
L0049:
; globals.py:6
0049:	drop
L0050:
0050:	local.get 0x01
0052:	local.get 0x00
0054:	const.get 0x0006
0057:	call
0058:	br L0034
; O2
func __main__.<module>
; globals.py:0
0000:	global.get 0x0000
0003:	local.tee 0x00
0005:	const.get 0x0007
0008:	i32.ne
0009:	br_if L0076
0012:	const.get 0x0008
0015:	global.set 0x0000
0018:	const.get 0x0000
0021:	global.set 0x0001
0024:	const.get 0x0001
0027:	global.set 0x0002
; globals.py:1
0030:	i64.const 0x0000000000000000
0039:	global.set 0x0003
; globals.py:10
0042:	i64.const 0x0000000000000002
0051:	const.get 0x0002
0054:	call
0055:	drop
; globals.py:11
0056:	global.get 0x0003
0059:	local.tee 0x01
0061:	const.get 0x0003
0064:	call
0065:	const.get 0x0004
0068:	string.concat
0069:	const.get 0x0005
0072:	call
0073:	br L0076
L0076:

func __main__.bump
; globals.py:6
0000:	global.get 0x0003
0003:	local.set 0x01
0005:	local.get 0x01
0007:	ref.test 0x0000
0010:	local.get 0x00
0012:	ref.test 0x0000
0015:	i32.and
0016:	i32.eqz
0017:	br_if L0050
0020:	local.get 0x01
0022:	ref.cast 0x0000
0025:	local.get 0x00
0027:	ref.cast 0x0000
0030:	i64.add_ovf_s
0031:	br_if L0049
L0034:
0034:	local.set 0x01
0036:	local.get 0x01
0038:	global.set 0x0003
; globals.py:7
0041:	global.get 0x0003
0044:	local.set 0x01
0046:	local.get 0x01
0048:	return
L0049:
; globals.py:6
0049:	drop
L0050:
0050:	local.get 0x01
0052:	local.get 0x00
0054:	const.get 0x0006
0057:	call
0058:	br L0034
