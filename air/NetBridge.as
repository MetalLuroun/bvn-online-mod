package {
    import flash.desktop.NativeProcess;
    import flash.desktop.NativeProcessStartupInfo;
    import flash.events.*;
    import flash.filesystem.File;
    import flash.system.Capabilities;

    public final class NetBridge {
        private var process:NativeProcess;
        private var queue:String="";
        private var emit:Function;
        private var closed:Boolean;
        private var plugin:Boolean;
        public var available:Boolean=false;

        public function NetBridge(listener:Function,asPlugin:Boolean=false){emit=listener;plugin=asPlugin}
        public function start():void{
            try{
                if(!NativeProcess.isSupported)throw new Error("NativeProcess unavailable");
                var info:NativeProcessStartupInfo=new NativeProcessStartupInfo();
                var exe:String=Capabilities.os.indexOf("Windows")==0?"dvn-net.exe":"dvn-net";
                info.executable=File.applicationDirectory.resolvePath((plugin?"BVN-Online/":"")+exe);
                if(!File.applicationStorageDirectory.exists)File.applicationStorageDirectory.createDirectory();
                info.workingDirectory=File.applicationStorageDirectory;
                process=new NativeProcess();
                process.addEventListener(ProgressEvent.STANDARD_OUTPUT_DATA,read);
                process.addEventListener(ProgressEvent.STANDARD_ERROR_DATA,discard);
                process.addEventListener(IOErrorEvent.STANDARD_INPUT_IO_ERROR,failed);
                process.addEventListener(IOErrorEvent.STANDARD_OUTPUT_IO_ERROR,failed);
                process.addEventListener(NativeProcessExitEvent.EXIT,failed);
                process.start(info);
            }catch(error:Error){failed(null)}
        }
        private function discard(e:ProgressEvent):void{
            if(process.standardError.bytesAvailable)process.standardError.readUTFBytes(process.standardError.bytesAvailable);
        }
        private function read(e:ProgressEvent):void{
            queue+=process.standardOutput.readUTFBytes(process.standardOutput.bytesAvailable);
            if(queue.length>65536){failed(null);return}
            var end:int=queue.indexOf("\n");
            while(end>=0){
                var line:String=queue.substring(0,end);queue=queue.substr(end+1);
                var event:Object;
                try{event=JSON.parse(line)}catch(err:Error){failed(null);return}
                if(event.t=="hello")available=true;
                emit(event);
                end=queue.indexOf("\n");
            }
        }
        private function failed(e:Event):void{
            if(closed)return;
            available=false;closed=true;
            emit({t:"error",text:"联机组件未运行，请完整解压后重新打开游戏。"});
        }
        public function write(payload:Object):void{
            if(!process||closed||!process.running)return;
            try{process.standardInput.writeUTFBytes(JSON.stringify(payload)+"\n")}catch(err:Error){failed(null)}
        }
        public function close():void{
            if(!process)return;
            if(process.running){
                write({t:"quit"});
                try{process.closeInput()}catch(e:Error){}
            }
            closed=true;
        }
    }
}
