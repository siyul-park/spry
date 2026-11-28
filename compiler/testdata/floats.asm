; O0
func __main__.<module>
@b0:
; floats.py:0
0000:	global.get 0x0000
0003:	local.set 0x00
0005:	local.get 0x00
0007:	i32.eqz
0008:	br_if L0014
@b1:
0011:	br L0102
@b2:
L0014:
0014:	i32.const 0x00000000
0019:	i32.eqz
0020:	global.set 0x0000
0023:	const.get 0x0000
0026:	global.set 0x0001
0029:	const.get 0x0001
0032:	global.set 0x0002
; floats.py:13
0035:	f64.const 0x4000000000000000
0044:	f64.const 0x4010000000000000
0053:	const.get 0x0002
0056:	call
0057:	local.set 0x01
0059:	f64.const 0x3FF0000000000000
0068:	const.get 0x0003
0071:	call
0072:	local.set 0x02
0074:	local.get 0x01
0076:	const.get 0x0004
0079:	call
0080:	const.get 0x0005
0083:	string.concat
0084:	local.get 0x02
0086:	const.get 0x0004
0089:	call
0090:	string.concat
0091:	const.get 0x0006
0094:	string.concat
0095:	const.get 0x0007
0098:	call
0099:	br L0102
L0102:
0102:	nop

func __main__.poly
.local 0 x
.local 1 y
@b0:
; floats.py:2
0000:	local.get 0x01
0002:	f64.const 0x0000000000000000
0011:	f64.eq
0012:	br_if L0041
0015:	local.get 0x00
0017:	local.get 0x01
0019:	f64.div
L0020:
0020:	local.set 0x02
0022:	local.get 0x00
0024:	local.get 0x01
0026:	f64.mul
0027:	local.get 0x02
0029:	f64.sub
0030:	f64.const 0x3FF8000000000000
0039:	f64.add
0040:	return
L0041:
0041:	local.get 0x00
0043:	local.get 0x01
0045:	const.get 0x0008
0048:	call
0049:	br L0020

func __main__.spin
.local 0 x
.local 1 i
.local 2 x
.local 1 i
@b0:
; floats.py:7
0000:	i64.const 0x0000000000000000
0009:	local.get 0x00
0011:	local.set 0x02
0013:	local.set 0x01
@b1:
L0015:
0015:	local.get 0x01
0017:	ref.test 0x0000
0020:	i32.eqz
0021:	br_if L0092
0024:	local.get 0x01
0026:	ref.cast 0x0000
0029:	i64.const 0x0000000000000003
0038:	i64.lt_s
L0039:
0039:	i32.eqz
0040:	br_if L0089
@b2:
; floats.py:9
0043:	local.get 0x01
0045:	ref.test 0x0000
0048:	i32.eqz
0049:	br_if L0111
0052:	local.get 0x01
0054:	ref.cast 0x0000
0057:	i64.const 0x0000000000000001
0066:	i64.add_ovf_s
0067:	br_if L0110
L0070:
0070:	local.set 0x01
; floats.py:8
0072:	local.get 0x02
0074:	f64.const 0x3FF8000000000000
0083:	f64.mul
; floats.py:9
0084:	local.set 0x02
0086:	br L0015
@b3:
@b4:
L0089:
; floats.py:10
0089:	local.get 0x02
0091:	return
L0092:
; floats.py:7
0092:	local.get 0x01
0094:	i64.const 0x0000000000000003
0103:	const.get 0x0009
0106:	call
0107:	br L0039
L0110:
; floats.py:9
0110:	drop
L0111:
0111:	local.get 0x01
0113:	i64.const 0x0000000000000001
0122:	const.get 0x000A
0125:	call
0126:	br L0070
; O2
func __main__.<module>
; floats.py:0
0000:	global.get 0x0000
0003:	local.tee 0x00
0005:	const.get 0x000B
0008:	i32.ne
0009:	br_if L0097
0012:	const.get 0x000C
0015:	global.set 0x0000
0018:	const.get 0x0000
0021:	global.set 0x0001
0024:	const.get 0x0001
0027:	global.set 0x0002
; floats.py:13
0030:	f64.const 0x4000000000000000
0039:	f64.const 0x4010000000000000
0048:	const.get 0x0002
0051:	call
0052:	local.set 0x01
0054:	f64.const 0x3FF0000000000000
0063:	const.get 0x0003
0066:	call
0067:	local.set 0x02
0069:	local.get 0x01
0071:	const.get 0x0004
0074:	call
0075:	const.get 0x0005
0078:	string.concat
0079:	local.get 0x02
0081:	const.get 0x0004
0084:	call
0085:	string.concat
0086:	const.get 0x0006
0089:	string.concat
0090:	const.get 0x0007
0093:	call
0094:	br L0097
L0097:

func __main__.poly
; floats.py:2
0000:	local.get 0x01
0002:	f64.const 0x0000000000000000
0011:	f64.ne
0012:	br_if L0026
0015:	local.get 0x00
0017:	local.get 0x01
0019:	const.get 0x0008
0022:	call
0023:	br L0031
L0026:
0026:	local.get 0x00
0028:	local.get 0x01
0030:	f64.div
L0031:
0031:	local.set 0x02
0033:	local.get 0x00
0035:	local.get 0x01
0037:	f64.mul
0038:	local.get 0x02
0040:	f64.sub
0041:	f64.const 0x3FF8000000000000
0050:	f64.add
0051:	return

func __main__.spin
; floats.py:7
0000:	i64.const 0x0000000000000000
0009:	local.get 0x00
0011:	local.set 0x02
0013:	local.set 0x01
L0015:
0015:	local.get 0x01
0017:	ref.test 0x0000
0020:	i32.eqz
0021:	br_if L0092
0024:	local.get 0x01
0026:	ref.cast 0x0000
0029:	i64.const 0x0000000000000003
0038:	i64.lt_s
L0039:
0039:	i32.eqz
0040:	br_if L0089
; floats.py:9
0043:	local.get 0x01
0045:	ref.test 0x0000
0048:	i32.eqz
0049:	br_if L0111
0052:	local.get 0x01
0054:	ref.cast 0x0000
0057:	i64.const 0x0000000000000001
0066:	i64.add_ovf_s
0067:	br_if L0110
L0070:
0070:	local.set 0x01
; floats.py:8
0072:	local.get 0x02
0074:	f64.const 0x3FF8000000000000
0083:	f64.mul
; floats.py:9
0084:	local.set 0x02
0086:	br L0015
L0089:
; floats.py:10
0089:	local.get 0x02
0091:	return
L0092:
; floats.py:7
0092:	local.get 0x01
0094:	i64.const 0x0000000000000003
0103:	const.get 0x0009
0106:	call
0107:	br L0039
L0110:
; floats.py:9
0110:	drop
L0111:
0111:	local.get 0x01
0113:	i64.const 0x0000000000000001
0122:	const.get 0x000A
0125:	call
0126:	br L0070
